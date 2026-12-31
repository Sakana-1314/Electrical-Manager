// Package ledger 对应原 services/ledger_service.py + repositories/ledger_repository.py：
// 台账表 / 台账浏览（台账记录）+ 分层标签。
//
// 规则要点：
//   - 标签是自引用邻接表，至多 3 层；可以改上级（含移为一级），超层或成环拒绝（400）；
//   - 同一父节点下不允许同名标签，重名 409；
//   - 标签还有子节点、或（连同子孙）已被台账记录引用时不允许删除（409），删除是物理删除；
//   - 标签节点的 item_count 是**直接**引用该标签的台账记录数；
//   - 台账记录的 tag_ids 落库前规范化为「去重 + 升序 + 英文逗号分隔」，读出还原成 id 列表并附名称与路径；
//   - 按标签筛选命中「选中标签及其全部子孙标签」的记录。
package ledger

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"

	"github.com/Sakana-1314/Electrical-Manager/server/internal/apperr"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/cache"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/db"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/domain"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/events"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/model"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/schema"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/service/common"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/web"
)

// MaxTagLevel 标签最多 3 层：根节点为第 1 层。
const MaxTagLevel = 3

// TagsCacheVersionScope 是标签树（含使用数量）的缓存版本作用域。
const TagsCacheVersionScope = "ledger:tags:global"

func bumpTags(s *db.Session) { cache.BumpAfterCommit(s, TagsCacheVersionScope) }

const tableItemImage = "ledger_image"

var (
	keywordColumns    = []string{"name", "model_spec", "subitem_no", "remark", "maker", "reviewer"}
	tagKeywordColumns = []string{"name", "remark"}
)

func pyStrip(s string) string { return strings.TrimFunc(s, common.PyIsSpace) }

func trim(v *string) *string {
	if v == nil {
		return nil
	}
	t := pyStrip(*v)
	if t == "" {
		return nil
	}
	return &t
}

// applyOptString 把三态文本归一化为可空字符串：null 或空白值都清空。
func applyOptString(opt web.Opt[string]) *string {
	if opt.Null {
		return nil
	}
	v := opt.V
	return trim(&v)
}

func scoped(_ *db.Session, _ string) (*common.Where, error) {
	return &common.Where{}, nil
}

func nonNil(items []schema.FileObjectRead) []schema.FileObjectRead {
	if items == nil {
		return []schema.FileObjectRead{}
	}
	return items
}

// parseDigitInt 对应 `part.strip().isdigit()` + `int(part)`（超出 int64 时取一个不会命中的大值）。
func parseDigitInt(part string) (int64, bool) {
	t := pyStrip(part)
	if t == "" {
		return 0, false
	}
	for _, r := range t {
		if r < '0' || r > '9' {
			return 0, false
		}
	}
	n, err := strconv.ParseInt(t, 10, 64)
	if err != nil {
		return math.MaxInt64, true
	}
	return n, true
}

// ParseTagIDs 把 ledger.tag_ids 的逗号分隔 id 串解析成去重升序的正整数列表。
func ParseTagIDs(value string) []int64 {
	if value == "" {
		return []int64{}
	}
	set := map[int64]bool{}
	for _, part := range strings.Split(value, ",") {
		if n, ok := parseDigitInt(part); ok && n > 0 {
			set[n] = true
		}
	}
	return sortedKeys(set)
}

// FormatTagIDs 规范化写入：去重、升序、英文逗号分隔；空集合写空串。
func FormatTagIDs(tagIDs []int64) string {
	set := map[int64]bool{}
	for _, id := range tagIDs {
		if id > 0 {
			set[id] = true
		}
	}
	keys := sortedKeys(set)
	parts := make([]string, len(keys))
	for i, id := range keys {
		parts[i] = strconv.FormatInt(id, 10)
	}
	return strings.Join(parts, ",")
}

func sortedKeys(set map[int64]bool) []int64 {
	out := make([]int64, 0, len(set))
	for k := range set {
		out = append(out, k)
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}

// ===== 查询 =====

func listTags(s *db.Session, keyword *string) ([]model.LedgerTag, error) {
	w, err := scoped(s, "")
	if err != nil {
		return nil, err
	}
	w.ContainsAny(tagKeywordColumns, keyword)
	items := []model.LedgerTag{}
	err = s.Select(&items, "SELECT "+model.ColsLedgerTag+" FROM ledger_tag"+w.SQL()+" ORDER BY id", w.Args...)
	return items, err
}

func getTag(s *db.Session, id int64) (*model.LedgerTag, error) {
	w, err := scoped(s, "")
	if err != nil {
		return nil, err
	}
	w.Add("id = ?", id)
	var t model.LedgerTag
	ok, err := s.Find(&t, "SELECT "+model.ColsLedgerTag+" FROM ledger_tag"+w.SQL(), w.Args...)
	if err != nil || !ok {
		return nil, err
	}
	return &t, nil
}

func findTagBySibling(s *db.Session, parentID *int64, name string, excludeID *int64) (*model.LedgerTag, error) {
	w, err := scoped(s, "")
	if err != nil {
		return nil, err
	}
	w.Add("name = ?", name)
	if parentID == nil {
		w.Add("parent_id IS NULL")
	} else {
		w.Add("parent_id = ?", *parentID)
	}
	if excludeID != nil {
		w.Add("id != ?", *excludeID)
	}
	var t model.LedgerTag
	ok, err := s.Find(&t, "SELECT "+model.ColsLedgerTag+" FROM ledger_tag"+w.SQL()+" LIMIT 1", w.Args...)
	if err != nil || !ok {
		return nil, err
	}
	return &t, nil
}

func countChildren(s *db.Session, tagID int64) (int64, error) {
	w, err := scoped(s, "")
	if err != nil {
		return 0, err
	}
	w.Add("parent_id = ?", tagID)
	var n int64
	err = s.Get(&n, "SELECT COUNT(id) FROM ledger_tag"+w.SQL(), w.Args...)
	return n, err
}

// tagIDMatch：ledger.tag_ids 是否包含某个标签 id（`1,12` 不会被 `1` 误命中）。
func tagIDMatch(tagID int64) (string, any) {
	return "CONCAT(',', tag_ids, ',') LIKE ?", "%," + strconv.FormatInt(tagID, 10) + ",%"
}

func listItemTagIDs(s *db.Session) ([]string, error) {
	w, err := scoped(s, "")
	if err != nil {
		return nil, err
	}
	w.Add("tag_ids != ''")
	var out []string
	err = s.Select(&out, "SELECT tag_ids FROM ledger"+w.SQL(), w.Args...)
	return out, err
}

func filterUsedTagIDs(s *db.Session, tagIDs []int64) (map[int64]bool, error) {
	used := map[int64]bool{}
	for _, id := range tagIDs {
		w, err := scoped(s, "")
		if err != nil {
			return nil, err
		}
		cond, arg := tagIDMatch(id)
		w.Add(cond, arg)
		var found int64
		ok, err := s.Find(&found, "SELECT id FROM ledger"+w.SQL()+" LIMIT 1", w.Args...)
		if err != nil {
			return nil, err
		}
		if ok {
			used[id] = true
		}
	}
	return used, nil
}

// ===== 层级计算（纯逻辑） =====

type tagMap map[int64]*model.LedgerTag

func toMap(tags []model.LedgerTag) tagMap {
	m := make(tagMap, len(tags))
	for i := range tags {
		m[tags[i].ID] = &tags[i]
	}
	return m
}

func childCounts(tags []model.LedgerTag) map[int64]int64 {
	out := map[int64]int64{}
	for _, t := range tags {
		if t.ParentID != nil {
			out[*t.ParentID]++
		}
	}
	return out
}

func childrenMap(tags []model.LedgerTag) map[int64][]int64 {
	out := map[int64][]int64{}
	for _, t := range tags {
		if t.ParentID != nil {
			out[*t.ParentID] = append(out[*t.ParentID], t.ID)
		}
	}
	return out
}

// subtreeIDs 根节点及其全部子孙。
func subtreeIDs(children map[int64][]int64, rootID int64) []int64 {
	var collected []int64
	stack := []int64{rootID}
	for len(stack) > 0 {
		cur := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		collected = append(collected, cur)
		stack = append(stack, children[cur]...)
	}
	return collected
}

// tagLevel 节点层级（从 1 起）：沿 parent_id 往上数；父节点缺失或成环时按当前结果封顶。
func tagLevel(byID tagMap, tag *model.LedgerTag) int64 {
	level := int64(1)
	cur := tag
	visited := map[int64]bool{tag.ID: true}
	for cur.ParentID != nil {
		parent := byID[*cur.ParentID]
		if parent == nil || visited[parent.ID] {
			break
		}
		visited[parent.ID] = true
		cur = parent
		level++
	}
	return level
}

// TagPath 完整层级路径，如「配电柜 / 低压柜 / 抽屉柜」。
func TagPath(byID map[int64]*model.LedgerTag, tag *model.LedgerTag) string {
	names := []string{tag.Name}
	cur := tag
	visited := map[int64]bool{tag.ID: true}
	for cur.ParentID != nil {
		parent := byID[*cur.ParentID]
		if parent == nil || visited[parent.ID] {
			break
		}
		visited[parent.ID] = true
		names = append(names, parent.Name)
		cur = parent
	}
	for i, j := 0, len(names)-1; i < j; i, j = i+1, j-1 {
		names[i], names[j] = names[j], names[i]
	}
	return strings.Join(names, " / ")
}

func isInSubtree(byID tagMap, node *model.LedgerTag, rootID int64) bool {
	cur := node
	visited := map[int64]bool{}
	for cur != nil && !visited[cur.ID] {
		if cur.ID == rootID {
			return true
		}
		visited[cur.ID] = true
		if cur.ParentID == nil {
			cur = nil
		} else {
			cur = byID[*cur.ParentID]
		}
	}
	return false
}

func deepestDepth(byID tagMap, children map[int64][]int64, tag *model.LedgerTag) int64 {
	deepest := tagLevel(byID, tag)
	visited := map[int64]bool{tag.ID: true}
	stack := subtreeIDs(children, tag.ID)
	for len(stack) > 0 {
		id := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if visited[id] {
			continue
		}
		visited[id] = true
		cur := byID[id]
		if cur == nil {
			continue
		}
		if l := tagLevel(byID, cur); l > deepest {
			deepest = l
		}
	}
	return deepest
}

func containsID(items []int64, id int64) bool {
	for _, v := range items {
		if v == id {
			return true
		}
	}
	return false
}

func maxLevelErr(msg string) error { return apperr.New("LEDGER_TAG_MAX_LEVEL", msg) }

func validatedNewParent(byID tagMap, children map[int64][]int64, tag *model.LedgerTag, parentID int64) (*model.LedgerTag, error) {
	if parentID == tag.ID || containsID(subtreeIDs(children, tag.ID), parentID) {
		return nil, maxLevelErr(fmt.Sprintf("标签最多 %d 层，不能把「%s」移到它自己或其子孙标签下", MaxTagLevel, tag.Name))
	}
	parent := byID[parentID]
	if parent == nil {
		return nil, apperr.NotFound("上级标签")
	}
	shift := tagLevel(byID, parent) + 1 - tagLevel(byID, tag)
	if deepestDepth(byID, children, tag)+shift > MaxTagLevel {
		return nil, maxLevelErr(fmt.Sprintf("标签最多 %d 层，移到该上级后「%s」及其子标签会超过 %d 层", MaxTagLevel, tag.Name, MaxTagLevel))
	}
	return parent, nil
}

// ===== 读模型 =====

func itemCounts(s *db.Session) (map[int64]int64, error) {
	rows, err := listItemTagIDs(s)
	if err != nil {
		return nil, err
	}
	out := map[int64]int64{}
	for _, r := range rows {
		for _, id := range ParseTagIDs(r) {
			out[id]++
		}
	}
	return out, nil
}

func tagReads(s *db.Session, tags []*model.LedgerTag, byID tagMap, cc, ic map[int64]int64) ([]schema.LedgerTagRead, error) {
	out := make([]schema.LedgerTagRead, len(tags))
	for i, t := range tags {
		out[i] = schema.LedgerTagRead{
			ID: t.ID, ParentID: t.ParentID, Name: t.Name, Remark: t.Remark,
			Level: tagLevel(byID, t), ChildCount: cc[t.ID], ItemCount: ic[t.ID],
			Images: []schema.FileObjectRead{}, CreatedAt: common.UTC(t.CreatedAt), UpdatedAt: common.UTC(t.UpdatedAt), Version: t.Version,
		}
	}
	return out, nil
}

type ledgerParentRow struct {
	ID        int64  `db:"id"`
	Name      string `db:"name"`
	ModelSpec string `db:"model_spec"`
}

type ledgerChildCountRow struct {
	ParentID   int64 `db:"parent_id"`
	ChildCount int64 `db:"child_count"`
}

func itemReads(s *db.Session, items []model.Ledger, byID tagMap) ([]schema.LedgerItemRead, error) {
	ids := make([]int64, len(items))
	parentIDs := []int64{}
	for i := range items {
		ids[i] = items[i].ID
		if items[i].ParentID != nil {
			parentIDs = append(parentIDs, *items[i].ParentID)
		}
	}
	images, err := loadImages(s, tableItemImage, "ledger_id", ids)
	if err != nil {
		return nil, err
	}
	parents := map[int64]schema.LedgerItemParentRead{}
	if len(parentIDs) > 0 {
		var rows []ledgerParentRow
		if err := s.SelectIn(&rows, "SELECT id, name, model_spec FROM ledger WHERE id IN (?)", parentIDs); err != nil {
			return nil, err
		}
		for _, row := range rows {
			parents[row.ID] = schema.LedgerItemParentRead{ID: row.ID, Name: row.Name, ModelSpec: row.ModelSpec}
		}
	}
	childCounts := map[int64]int64{}
	if len(ids) > 0 {
		var rows []ledgerChildCountRow
		if err := s.SelectIn(&rows, "SELECT parent_id, COUNT(*) AS child_count FROM ledger WHERE parent_id IN (?) GROUP BY parent_id", ids); err != nil {
			return nil, err
		}
		for _, row := range rows {
			childCounts[row.ParentID] = row.ChildCount
		}
	}
	out := make([]schema.LedgerItemRead, len(items))
	for i := range items {
		it := &items[i]
		refs := []schema.LedgerTagRefRead{}
		tagIDs := []int64{}
		for _, id := range ParseTagIDs(it.TagIds) {
			t := byID[id]
			if t == nil {
				// 防御：标签被手工删除后残留的 id 直接跳过。
				continue
			}
			refs = append(refs, schema.LedgerTagRefRead{ID: t.ID, Name: t.Name, Path: TagPath(byID, t)})
			tagIDs = append(tagIDs, t.ID)
		}
		var parent *schema.LedgerItemParentRead
		if it.ParentID != nil {
			if p, ok := parents[*it.ParentID]; ok {
				pp := p
				parent = &pp
			}
		}
		out[i] = schema.LedgerItemRead{
			ID: it.ID, ParentID: it.ParentID, Parent: parent, ChildCount: childCounts[it.ID],
			Children: []schema.LedgerItemChildRead{},
			Name:     it.Name, ModelSpec: it.ModelSpec, SubitemNo: it.SubitemNo, Quantity: it.Quantity,
			UnitName: it.UnitName, Usage: it.Usage, Remark: it.Remark, Maker: it.Maker, Reviewer: it.Reviewer,
			TagIDs: tagIDs, Tags: refs,
			Images: nonNil(images[it.ID]), CreatedAt: common.UTC(it.CreatedAt), UpdatedAt: common.UTC(it.UpdatedAt), Version: it.Version,
		}
	}
	return out, nil
}

type ledgerChildRow struct {
	ID         int64  `db:"id"`
	Name       string `db:"name"`
	ModelSpec  string `db:"model_spec"`
	Quantity   int64  `db:"quantity"`
	UnitName   string `db:"unit_name"`
	ChildCount int64  `db:"child_count"`
}

func loadItemChildren(s *db.Session, parentID int64) ([]schema.LedgerItemChildRead, error) {
	var rows []ledgerChildRow
	if err := s.Select(&rows, "SELECT l.id, l.name, l.model_spec, l.quantity, l.unit_name, "+
		"(SELECT COUNT(*) FROM ledger g WHERE g.parent_id = l.id) AS child_count "+
		"FROM ledger l WHERE l.parent_id = ? ORDER BY l.id", parentID); err != nil {
		return nil, err
	}
	out := make([]schema.LedgerItemChildRead, len(rows))
	for i, row := range rows {
		out[i] = schema.LedgerItemChildRead{
			ID: row.ID, Name: row.Name, ModelSpec: row.ModelSpec,
			Quantity: row.Quantity, UnitName: row.UnitName, ChildCount: row.ChildCount,
		}
	}
	return out, nil
}

// ===== 标签 =====

// ListTags 标签列表（平铺）。scope="orphan" 只留孤立标签；scope="tree" 只留处在层级里的节点。
func ListTags(s *db.Session, keyword *string, scope *string) ([]schema.LedgerTagRead, error) {
	tags, err := listTags(s, trim(keyword))
	if err != nil {
		return nil, err
	}
	byID := toMap(tags)
	cc := childCounts(tags)
	ic, err := itemCounts(s)
	if err != nil {
		return nil, err
	}
	ptrs := make([]*model.LedgerTag, len(tags))
	for i := range tags {
		ptrs[i] = &tags[i]
	}
	rows, err := tagReads(s, ptrs, byID, cc, ic)
	if err != nil {
		return nil, err
	}
	if scope == nil {
		return rows, nil
	}
	out := []schema.LedgerTagRead{}
	for _, r := range rows {
		switch *scope {
		case "orphan":
			if r.ParentID == nil && r.ChildCount == 0 {
				out = append(out, r)
			}
		case "tree":
			if r.ParentID != nil || r.ChildCount > 0 {
				out = append(out, r)
			}
		default:
			out = append(out, r)
		}
	}
	return out, nil
}

// TagPathOptions 标签的「id + 名称 + 完整层级路径」清单（平铺）。
// 小程序只做单选下拉，直接给路径（如「一级 / 二级」），不必在手机上画树。
func TagPathOptions(s *db.Session) ([]schema.LedgerTagRefRead, error) {
	tags, err := listTags(s, nil)
	if err != nil {
		return nil, err
	}
	byID := toMap(tags)
	out := make([]schema.LedgerTagRefRead, len(tags))
	for i := range tags {
		out[i] = schema.LedgerTagRefRead{ID: tags[i].ID, Name: tags[i].Name, Path: TagPath(byID, &tags[i])}
	}
	return out, nil
}

// GetTagRead 单个标签读模型，不存在报 NOT_FOUND「标签不存在」。
func GetTagRead(s *db.Session, tagID int64) (schema.LedgerTagRead, error) {
	tags, err := listTags(s, nil)
	if err != nil {
		return schema.LedgerTagRead{}, err
	}
	byID := toMap(tags)
	tag := byID[tagID]
	if tag == nil {
		return schema.LedgerTagRead{}, apperr.NotFound("标签")
	}
	ic, err := itemCounts(s)
	if err != nil {
		return schema.LedgerTagRead{}, err
	}
	rows, err := tagReads(s, []*model.LedgerTag{tag}, byID, childCounts(tags), ic)
	if err != nil {
		return schema.LedgerTagRead{}, err
	}
	return rows[0], nil
}

func duplicateTag(name string) error {
	return apperr.New("DUPLICATE_LEDGER_TAG", fmt.Sprintf("同一层级下已有标签「%s」", name))
}

func CreateTag(s *db.Session, data schema.LedgerTagCreate) (schema.LedgerTagRead, error) {
	tags, err := listTags(s, nil)
	if err != nil {
		return schema.LedgerTagRead{}, err
	}
	byID := toMap(tags)
	if data.ParentID != nil {
		parent := byID[*data.ParentID]
		if parent == nil {
			return schema.LedgerTagRead{}, apperr.NotFound("上级标签")
		}
		if tagLevel(byID, parent) >= MaxTagLevel {
			return schema.LedgerTagRead{}, maxLevelErr(fmt.Sprintf("标签最多 %d 层，不能再往下新增子标签", MaxTagLevel))
		}
	}
	existing, err := findTagBySibling(s, data.ParentID, data.Name, nil)
	if err != nil {
		return schema.LedgerTagRead{}, err
	}
	if existing != nil {
		return schema.LedgerTagRead{}, duplicateTag(data.Name)
	}
	now := common.UTCNow()
	id, err := s.Insert("INSERT INTO ledger_tag (parent_id, name, remark, created_at, updated_at, version) VALUES (?, ?, ?, ?, ?, ?)",
		data.ParentID, data.Name, trim(data.Remark), now, now, 1)
	if err != nil {
		return schema.LedgerTagRead{}, err
	}
	bumpTags(s)
	return GetTagRead(s, id)
}

func ensureSiblingNameFree(s *db.Session, parentID *int64, name string, excludeID int64) error {
	existing, err := findTagBySibling(s, parentID, name, &excludeID)
	if err != nil {
		return err
	}
	if existing != nil {
		return duplicateTag(name)
	}
	return nil
}

func equalPtr(a, b *int64) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}

func UpdateTag(s *db.Session, tagID int64, data schema.LedgerTagUpdate) (schema.LedgerTagRead, error) {
	tag, err := getTag(s, tagID)
	if err != nil {
		return schema.LedgerTagRead{}, err
	}
	if tag == nil {
		return schema.LedgerTagRead{}, apperr.NotFound("标签")
	}
	if err := apperr.ValidateVersion(&data.Version, tag.Version); err != nil {
		return schema.LedgerTagRead{}, err
	}
	// parent_id 只在请求里出现时才处理：传 null = 移为一级，不传 = 不改上级。
	reqParent := data.ParentID.Ptr()
	reparent := data.ParentID.Set && !equalPtr(reqParent, tag.ParentID)
	newParentID := tag.ParentID
	if reparent {
		newParentID = reqParent
		tags, err := listTags(s, nil)
		if err != nil {
			return schema.LedgerTagRead{}, err
		}
		if newParentID != nil {
			if _, err := validatedNewParent(toMap(tags), childrenMap(tags), tag, *newParentID); err != nil {
				return schema.LedgerTagRead{}, err
			}
		}
	}
	nameChanged := data.Name != nil && *data.Name != tag.Name
	if reparent || nameChanged {
		name := tag.Name
		if data.Name != nil && *data.Name != "" {
			name = *data.Name
		}
		if err := ensureSiblingNameFree(s, newParentID, name, tag.ID); err != nil {
			return schema.LedgerTagRead{}, err
		}
	}
	if nameChanged {
		tag.Name = *data.Name
	}
	if reparent {
		tag.ParentID = newParentID
	}
	if data.Remark != nil {
		tag.Remark = trim(data.Remark)
	}
	prevTagVersion := tag.Version
	tag.Version++
	tag.UpdatedAt = common.UTCNow()
	w, err := scoped(s, "")
	if err != nil {
		return schema.LedgerTagRead{}, err
	}
	w.Add("id = ?", tag.ID).Add("version = ?", prevTagVersion)
	res, err := s.Exec("UPDATE ledger_tag SET parent_id = ?, name = ?, remark = ?, version = ?, updated_at = ?"+w.SQL(),
		append([]any{tag.ParentID, tag.Name, tag.Remark, tag.Version, tag.UpdatedAt}, w.Args...)...)
	if err != nil {
		return schema.LedgerTagRead{}, err
	}
	if err := common.RequireVersionWrite(s, res, prevTagVersion, "SELECT version FROM ledger_tag WHERE id = ?", tag.ID); err != nil {
		return schema.LedgerTagRead{}, err
	}
	bumpTags(s)
	return GetTagRead(s, tagID)
}

func DeleteTag(s *db.Session, tagID int64, expectedVersion *int64) error {
	tags, err := listTags(s, nil)
	if err != nil {
		return err
	}
	byID := toMap(tags)
	tag := byID[tagID]
	if tag == nil {
		return apperr.NotFound("标签")
	}
	if err := apperr.ValidateVersion(expectedVersion, tag.Version); err != nil {
		return err
	}
	n, err := countChildren(s, tag.ID)
	if err != nil {
		return err
	}
	if n > 0 {
		return apperr.New("LEDGER_TAG_HAS_CHILDREN", fmt.Sprintf("标签「%s」下还有子标签，请先删除子标签", tag.Name)).WithStatus(409)
	}
	// 子孙一并检查：删除父节点会带走整棵子树，子树里有任何一个被引用都不允许删。
	var subtree []int64
	for i := range tags {
		if isInSubtree(byID, &tags[i], tag.ID) {
			subtree = append(subtree, tags[i].ID)
		}
	}
	used, err := filterUsedTagIDs(s, subtree)
	if err != nil {
		return err
	}
	if len(used) > 0 {
		names := []string{}
		for _, id := range sortedKeys(used) {
			names = append(names, byID[id].Name)
		}
		return apperr.New("LEDGER_TAG_IN_USE", fmt.Sprintf("标签「%s」已被台账记录引用（%s），请先解除引用", tag.Name, strings.Join(names, "、"))).WithStatus(409)
	}
	w, err := scoped(s, "")
	if err != nil {
		return err
	}
	w.Add("id = ?", tag.ID)
	if expectedVersion != nil {
		w.Add("version = ?", *expectedVersion)
	}
	res, err := s.Exec("DELETE FROM ledger_tag"+w.SQL(), w.Args...)
	if err != nil {
		return err
	}
	if expectedVersion != nil {
		if err := common.RequireVersionWrite(s, res, *expectedVersion, "SELECT version FROM ledger_tag WHERE id = ?", tag.ID); err != nil {
			return err
		}
	}
	bumpTags(s)
	return nil
}

// ===== 台账记录 =====

func nodeScopeValue(nodeScope *string) string {
	if nodeScope == nil {
		return "leaf"
	}
	switch strings.TrimSpace(*nodeScope) {
	case "leaf", "parent", "all":
		return strings.TrimSpace(*nodeScope)
	default:
		return "leaf"
	}
}

// ledgerKeywordCondition 在自身字段和直接父台账的名称/型号上做 OR 关键词匹配。
func ledgerKeywordCondition(keyword *string) (string, []any) {
	terms := common.SplitOrSearchTerms(trim(keyword))
	if len(terms) == 0 {
		return "", nil
	}
	groups := make([]string, 0, len(terms))
	args := []any{}
	for _, term := range terms {
		pattern := "%" + common.LikeEscape(term) + "%"
		parts := make([]string, 0, len(keywordColumns)+1)
		for _, col := range keywordColumns {
			parts = append(parts, "ledger."+col+" LIKE ? ESCAPE '/'")
			args = append(args, pattern)
		}
		parts = append(parts, "EXISTS (SELECT 1 FROM ledger p WHERE p.id = ledger.parent_id AND "+
			"(p.name LIKE ? ESCAPE '/' OR p.model_spec LIKE ? ESCAPE '/'))")
		args = append(args, pattern, pattern)
		groups = append(groups, "("+strings.Join(parts, " OR ")+")")
	}
	return "(" + strings.Join(groups, " OR ") + ")", args
}

// ListItems 台账列表：tagIDs 是英文逗号分隔的标签 id 串，命中任一（含其子孙）即返回；按创建时间倒序分页。
// nodeScope 缺省 leaf（只查没有下级的叶子台账），parent 只查有下级的父台账，all 查询全部节点。
func ListItems(s *db.Session, keyword, tagIDs, nodeScope *string, page, pageSize int64) ([]schema.LedgerItemRead, int64, error) {
	return ListItemsFiltered(s, keyword, tagIDs, nodeScope, nil, nil, page, pageSize)
}

// ledgerUnassignedLocation 是台账浏览中「未设置位置」分组的查询参数值。
const ledgerUnassignedLocation = "__unassigned__"

// addLedgerTreeFilter 把台账浏览的层级筛选条件写入查询：
// parentID="root" 只看顶层台账，parentID=<id> 只看该台账的直接下级；
// location=<subitem_no> 只看该位置分组下的顶层台账，location=__unassigned__ 看未填位置的顶层台账。
func addLedgerTreeFilter(w *common.Where, parentID, location *string) error {
	if location != nil {
		loc := strings.TrimSpace(*location)
		if loc != "" {
			w.Add("ledger.parent_id IS NULL")
			if loc == ledgerUnassignedLocation {
				w.Add("(ledger.subitem_no IS NULL OR ledger.subitem_no = '')")
			} else {
				w.Add("ledger.subitem_no = ?", loc)
			}
		}
	}
	if parentID != nil {
		p := strings.TrimSpace(*parentID)
		switch {
		case p == "":
		case p == "root":
			w.Add("ledger.parent_id IS NULL")
		default:
			n, ok := parseDigitInt(p)
			if !ok || n <= 0 {
				return apperr.New("VALIDATION_ERROR", "parent_id 不合法").WithStatus(422)
			}
			w.Add("ledger.parent_id = ?", n)
		}
	}
	return nil
}

// ListItemsFiltered 是 ListItems 的扩展版本：额外支持台账浏览页的层级 / 位置筛选。
func ListItemsFiltered(s *db.Session, keyword, tagIDs, nodeScope, parentID, location *string, page, pageSize int64) ([]schema.LedgerItemRead, int64, error) {
	tags, err := listTags(s, nil)
	if err != nil {
		return nil, 0, err
	}
	byID := toMap(tags)
	selected := []int64{}
	if tagIDs != nil {
		selected = ParseTagIDs(*tagIDs)
	}
	matched := map[int64]bool{}
	if len(selected) > 0 {
		children := childrenMap(tags)
		for _, id := range selected {
			if byID[id] != nil {
				for _, sub := range subtreeIDs(children, id) {
					matched[sub] = true
				}
			}
		}
		if len(matched) == 0 {
			// 选中的标签都不存在（例如手改 URL）：明确返回空结果，不当作「不限」。
			return []schema.LedgerItemRead{}, 0, nil
		}
	}
	w, err := scoped(s, "")
	if err != nil {
		return nil, 0, err
	}
	if cond, args := ledgerKeywordCondition(keyword); cond != "" {
		w.Add(cond, args...)
	}
	if err := addLedgerTreeFilter(w, parentID, location); err != nil {
		return nil, 0, err
	}
	switch nodeScopeValue(nodeScope) {
	case "leaf":
		w.Add("NOT EXISTS (SELECT 1 FROM ledger c WHERE c.parent_id = ledger.id)")
	case "parent":
		w.Add("EXISTS (SELECT 1 FROM ledger c WHERE c.parent_id = ledger.id)")
	}
	if len(matched) > 0 {
		var parts []string
		var args []any
		for _, id := range sortedKeys(matched) {
			cond, arg := tagIDMatch(id)
			parts = append(parts, cond)
			args = append(args, arg)
		}
		w.Add("("+strings.Join(parts, " OR ")+")", args...)
	}
	var total int64
	if err := s.Get(&total, "SELECT COUNT(id) FROM ledger"+w.SQL(), w.Args...); err != nil {
		return nil, 0, err
	}
	var items []model.Ledger
	args := append(append([]any{}, w.Args...), pageSize, common.Offset(page, pageSize))
	if err := s.Select(&items, "SELECT "+model.ColsLedger+" FROM ledger"+w.SQL()+" ORDER BY created_at DESC, id DESC LIMIT ? OFFSET ?", args...); err != nil {
		return nil, 0, err
	}
	reads, err := itemReads(s, items, byID)
	if err != nil {
		return nil, 0, err
	}
	return reads, total, nil
}

type ledgerTreeRow struct {
	ID        int64   `db:"id"`
	ParentID  *int64  `db:"parent_id"`
	Name      string  `db:"name"`
	ModelSpec string  `db:"model_spec"`
	SubitemNo *string `db:"subitem_no"`
}

func ledgerLocationLess(a, b string) bool {
	if a == b {
		return false
	}
	if a == "" {
		return false
	}
	if b == "" {
		return true
	}
	an, aok := parseDigitInt(a)
	bn, bok := parseDigitInt(b)
	switch {
	case aok && bok:
		if an != bn {
			return an < bn
		}
		return a < b
	case aok != bok:
		return aok
	default:
		return a < b
	}
}

// Tree 台账浏览左侧混合树：按顶层台账的 subitem_no 归出位置分组，设备 / 元器件层级由 parent_id 表达。
func Tree(s *db.Session) (schema.LedgerTreeRead, error) {
	w, err := scoped(s, "")
	if err != nil {
		return schema.LedgerTreeRead{}, err
	}
	var rows []ledgerTreeRow
	if err := s.Select(&rows, "SELECT id, parent_id, name, model_spec, subitem_no FROM ledger"+w.SQL()+" ORDER BY id", w.Args...); err != nil {
		return schema.LedgerTreeRead{}, err
	}
	childCounts := map[int64]int64{}
	rootCounts := map[string]int64{}
	for _, row := range rows {
		if row.ParentID != nil {
			childCounts[*row.ParentID]++
		} else {
			key := ""
			if row.SubitemNo != nil {
				key = strings.TrimSpace(*row.SubitemNo)
			}
			rootCounts[key]++
		}
	}
	keys := make([]string, 0, len(rootCounts))
	for key := range rootCounts {
		keys = append(keys, key)
	}
	sort.Slice(keys, func(i, j int) bool { return ledgerLocationLess(keys[i], keys[j]) })
	locations := make([]schema.LedgerTreeLocationRead, len(keys))
	for i, key := range keys {
		label := key
		if label == "" {
			label = "未设置位置"
		}
		locations[i] = schema.LedgerTreeLocationRead{Key: key, Label: label, RootCount: rootCounts[key]}
	}
	items := make([]schema.LedgerTreeItemRead, len(rows))
	for i, row := range rows {
		items[i] = schema.LedgerTreeItemRead{
			ID: row.ID, ParentID: row.ParentID, Name: row.Name, ModelSpec: row.ModelSpec,
			SubitemNo: row.SubitemNo, ChildCount: childCounts[row.ID],
		}
	}
	return schema.LedgerTreeRead{Locations: locations, Items: items}, nil
}

func getItem(s *db.Session, id int64) (*model.Ledger, error) {
	w, err := scoped(s, "")
	if err != nil {
		return nil, err
	}
	w.Add("id = ?", id)
	var it model.Ledger
	ok, err := s.Find(&it, "SELECT "+model.ColsLedger+" FROM ledger"+w.SQL(), w.Args...)
	if err != nil || !ok {
		return nil, err
	}
	return &it, nil
}

func tagMapAll(s *db.Session) (tagMap, error) {
	tags, err := listTags(s, nil)
	if err != nil {
		return nil, err
	}
	return toMap(tags), nil
}

func itemRead(s *db.Session, it *model.Ledger) (schema.LedgerItemRead, error) {
	byID, err := tagMapAll(s)
	if err != nil {
		return schema.LedgerItemRead{}, err
	}
	rows, err := itemReads(s, []model.Ledger{*it}, byID)
	if err != nil {
		return schema.LedgerItemRead{}, err
	}
	read := rows[0]
	children, err := loadItemChildren(s, it.ID)
	if err != nil {
		return schema.LedgerItemRead{}, err
	}
	read.Children = children
	read.ChildCount = int64(len(children))
	return read, nil
}

// GetItemsByIDs 按 id 批量读取台账读模型（共享链接快照用）；不保证返回顺序，缺省记录自动跳过。
func GetItemsByIDs(s *db.Session, ids []int64) ([]schema.LedgerItemRead, error) {
	if len(ids) == 0 {
		return []schema.LedgerItemRead{}, nil
	}
	tags, err := listTags(s, nil)
	if err != nil {
		return nil, err
	}
	var items []model.Ledger
	if err := s.SelectIn(&items, "SELECT "+model.ColsLedger+" FROM ledger WHERE id IN (?)", ids); err != nil {
		return nil, err
	}
	if len(items) == 0 {
		return []schema.LedgerItemRead{}, nil
	}
	return itemReads(s, items, toMap(tags))
}

// GetItemRead 台账详情读模型，不存在报 NOT_FOUND「台账记录不存在」。
func GetItemRead(s *db.Session, itemID int64) (schema.LedgerItemRead, error) {
	it, err := getItem(s, itemID)
	if err != nil {
		return schema.LedgerItemRead{}, err
	}
	if it == nil {
		return schema.LedgerItemRead{}, apperr.NotFound("台账记录")
	}
	return itemRead(s, it)
}

// validatedTagIDs 校验标签 id 全部存在，返回去重升序的规范化列表。
func validatedTagIDs(byID tagMap, tagIDs []int64) ([]int64, error) {
	missing := map[int64]bool{}
	set := map[int64]bool{}
	for _, id := range tagIDs {
		set[id] = true
		if byID[id] == nil {
			missing[id] = true
		}
	}
	if len(missing) > 0 {
		return nil, apperr.New("INVALID_TAG_ID", "标签不存在").WithDetails(apperr.D{"tag_ids": sortedKeys(missing)})
	}
	return sortedKeys(set), nil
}

func ledgerParentCycleError() error {
	return apperr.New("LEDGER_PARENT_CYCLE", "不能把台账设为自身或自己的下级台账")
}

// validateLedgerParent 校验上级台账存在且不会形成环。itemID=0 表示新建记录。
func validateLedgerParent(s *db.Session, itemID, parentID int64) error {
	if parentID <= 0 {
		return apperr.NotFound("上级台账")
	}
	if itemID > 0 && parentID == itemID {
		return ledgerParentCycleError()
	}
	visited := map[int64]bool{}
	cur := parentID
	for cur > 0 {
		if visited[cur] {
			return ledgerParentCycleError()
		}
		visited[cur] = true
		if itemID > 0 && cur == itemID {
			return ledgerParentCycleError()
		}
		var row struct {
			ID       int64  `db:"id"`
			ParentID *int64 `db:"parent_id"`
		}
		ok, err := s.Find(&row, "SELECT id, parent_id FROM ledger WHERE id = ?", cur)
		if err != nil {
			return err
		}
		if !ok {
			return apperr.NotFound("上级台账")
		}
		if row.ParentID == nil {
			return nil
		}
		cur = *row.ParentID
	}
	return nil
}

func CreateItem(s *db.Session, data schema.LedgerItemCreate) (schema.LedgerItemRead, error) {
	byID, err := tagMapAll(s)
	if err != nil {
		return schema.LedgerItemRead{}, err
	}
	tagIDs, err := validatedTagIDs(byID, data.TagIDs)
	if err != nil {
		return schema.LedgerItemRead{}, err
	}
	if data.ParentID != nil {
		if err := validateLedgerParent(s, 0, *data.ParentID); err != nil {
			return schema.LedgerItemRead{}, err
		}
	}
	fs, err := files(s, data.ImageIDs)
	if err != nil {
		return schema.LedgerItemRead{}, err
	}
	now := common.UTCNow()
	it := model.Ledger{
		ParentID: data.ParentID,
		Name:     data.Name, ModelSpec: data.ModelSpec, SubitemNo: trim(data.SubitemNo), Quantity: data.Quantity,
		UnitName: data.UnitName, Usage: data.Usage, Remark: trim(data.Remark),
		Maker: trim(data.Maker), Reviewer: trim(data.Reviewer), TagIds: FormatTagIDs(tagIDs),
		CreatedAt: now, UpdatedAt: now, Version: 1,
	}
	id, err := s.Insert("INSERT INTO ledger (parent_id, name, model_spec, subitem_no, quantity, unit_name, `usage`, remark, maker, reviewer, tag_ids, created_at, updated_at, version) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)",
		it.ParentID, it.Name, it.ModelSpec, it.SubitemNo, it.Quantity, it.UnitName, it.Usage, it.Remark, it.Maker, it.Reviewer, it.TagIds, it.CreatedAt, it.UpdatedAt, it.Version)
	if err != nil {
		return schema.LedgerItemRead{}, err
	}
	it.ID = id
	if err := insertImages(s, tableItemImage, "ledger_id", id, fs); err != nil {
		return schema.LedgerItemRead{}, err
	}
	rows, err := itemReads(s, []model.Ledger{it}, byID)
	if err != nil {
		return schema.LedgerItemRead{}, err
	}
	if err := events.Publish(s, domain.EventLedgerItemCreated, map[string]any{
		"id": id, "name": it.Name, "model_spec": it.ModelSpec, "subitem_no": it.SubitemNo,
	}); err != nil {
		return schema.LedgerItemRead{}, err
	}
	bumpTags(s)
	return rows[0], nil
}

func UpdateItem(s *db.Session, itemID int64, data schema.LedgerItemUpdate) (schema.LedgerItemRead, error) {
	it, err := getItem(s, itemID)
	if err != nil {
		return schema.LedgerItemRead{}, err
	}
	if it == nil {
		return schema.LedgerItemRead{}, apperr.NotFound("台账记录")
	}
	if err := apperr.ValidateVersion(&data.Version, it.Version); err != nil {
		return schema.LedgerItemRead{}, err
	}
	if data.ParentID.Set {
		if data.ParentID.Null {
			it.ParentID = nil
		} else {
			parentID := data.ParentID.V
			if err := validateLedgerParent(s, it.ID, parentID); err != nil {
				return schema.LedgerItemRead{}, err
			}
			it.ParentID = &parentID
		}
	}
	if data.Name != nil {
		it.Name = *data.Name
	}
	if data.ModelSpec != nil {
		it.ModelSpec = *data.ModelSpec
	}
	if data.SubitemNo.Set {
		it.SubitemNo = applyOptString(data.SubitemNo)
	}
	if data.Quantity != nil {
		it.Quantity = *data.Quantity
	}
	if data.UnitName != nil {
		it.UnitName = *data.UnitName
	}
	if data.Usage != nil {
		it.Usage = *data.Usage
	}
	if data.Remark.Set {
		it.Remark = applyOptString(data.Remark)
	}
	if data.Maker.Set {
		it.Maker = applyOptString(data.Maker)
	}
	if data.Reviewer.Set {
		it.Reviewer = applyOptString(data.Reviewer)
	}
	if data.TagIDs != nil {
		byID, err := tagMapAll(s)
		if err != nil {
			return schema.LedgerItemRead{}, err
		}
		ids, err := validatedTagIDs(byID, *data.TagIDs)
		if err != nil {
			return schema.LedgerItemRead{}, err
		}
		it.TagIds = FormatTagIDs(ids)
	}
	if data.ImageIDs != nil {
		fs, err := files(s, *data.ImageIDs)
		if err != nil {
			return schema.LedgerItemRead{}, err
		}
		if err := replaceImages(s, tableItemImage, "ledger_id", it.ID, fs); err != nil {
			return schema.LedgerItemRead{}, err
		}
	}
	prevVersion := it.Version
	it.Version++
	it.UpdatedAt = common.UTCNow()
	w, err := scoped(s, "")
	if err != nil {
		return schema.LedgerItemRead{}, err
	}
	w.Add("id = ?", it.ID).Add("version = ?", prevVersion)
	res, err := s.Exec("UPDATE ledger SET parent_id = ?, name = ?, model_spec = ?, subitem_no = ?, quantity = ?, unit_name = ?, `usage` = ?, remark = ?, maker = ?, reviewer = ?, tag_ids = ?, version = ?, updated_at = ?"+w.SQL(),
		append([]any{it.ParentID, it.Name, it.ModelSpec, it.SubitemNo, it.Quantity, it.UnitName, it.Usage, it.Remark, it.Maker, it.Reviewer, it.TagIds, it.Version, it.UpdatedAt}, w.Args...)...)
	if err != nil {
		return schema.LedgerItemRead{}, err
	}
	if err := common.RequireVersionWrite(s, res, prevVersion, "SELECT version FROM ledger WHERE id = ?", it.ID); err != nil {
		return schema.LedgerItemRead{}, err
	}
	if err := events.Publish(s, domain.EventLedgerItemUpdated, map[string]any{
		"id": it.ID, "name": it.Name, "model_spec": it.ModelSpec, "subitem_no": it.SubitemNo,
	}); err != nil {
		return schema.LedgerItemRead{}, err
	}
	bumpTags(s)
	return itemRead(s, it)
}

func DeleteItem(s *db.Session, itemID int64, expectedVersion *int64) error {
	it, err := getItem(s, itemID)
	if err != nil {
		return err
	}
	if it == nil {
		return apperr.NotFound("台账记录")
	}
	if err := apperr.ValidateVersion(expectedVersion, it.Version); err != nil {
		return err
	}
	var childCount int64
	if err := s.Get(&childCount, "SELECT COUNT(*) FROM ledger WHERE parent_id = ?", it.ID); err != nil {
		return err
	}
	if childCount > 0 {
		return apperr.New("LEDGER_ITEM_HAS_CHILDREN", "该台账下还有下级台账，请先移除或删除下级台账").WithStatus(409)
	}
	w, err := scoped(s, "")
	if err != nil {
		return err
	}
	w.Add("ledger_id = ?", it.ID)
	if _, err := s.Exec("DELETE FROM "+tableItemImage+w.SQL(), w.Args...); err != nil {
		return err
	}
	w, err = scoped(s, "")
	if err != nil {
		return err
	}
	w.Add("id = ?", it.ID)
	if expectedVersion != nil {
		w.Add("version = ?", *expectedVersion)
	}
	res, err := s.Exec("DELETE FROM ledger"+w.SQL(), w.Args...)
	if err != nil {
		return err
	}
	if expectedVersion != nil {
		if err := common.RequireVersionWrite(s, res, *expectedVersion, "SELECT version FROM ledger WHERE id = ?", it.ID); err != nil {
			return err
		}
	}
	if err := events.Publish(s, domain.EventLedgerItemUpdated, map[string]any{
		"id": it.ID, "name": it.Name, "deleted": true,
	}); err != nil {
		return err
	}
	bumpTags(s)
	return nil
}
