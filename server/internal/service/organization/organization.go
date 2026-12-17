// Package organization 是组织架构（全局树）：一级组织 + 二级单位，至多 MaxLevel 层。
//
// 规则要点：
//   - 同级名称唯一（数据库 COALESCE 表达式唯一索引兜底，服务端先查一次给出友好错误）；
//   - 至多 MaxLevel 层：新增子节点、改上级都会校验整棵子树移动后的最深层级；
//   - 默认组织唯一：新建用户 / 小程序新注册用户未指定组织时落在默认组织；
//     默认组织不能删除，也不能直接取消（先把别的组织设为默认）；
//   - 有子节点或仍有用户归属的组织不能删除。
package organization

import (
	"database/sql"
	"fmt"
	"strings"

	"github.com/Sakana-1314/Electrical-Manager/server/internal/apperr"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/cache"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/db"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/model"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/schema"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/service/common"
)

// MaxLevel 组织树最大层级（一级组织 = 1）。
const MaxLevel = 3

// CacheScope 是组织架构列表读缓存的版本作用域。
const CacheScope = "platform:organizations"

func trim(v *string) *string {
	if v == nil {
		return nil
	}
	t := strings.TrimSpace(*v)
	if t == "" {
		return nil
	}
	return &t
}

func parentKey(parentID *int64) int64 {
	if parentID == nil {
		return 0
	}
	return *parentID
}

func duplicateName(name string) error {
	return apperr.New("DUPLICATE_ORGANIZATION_NAME", fmt.Sprintf("同一上级下已有组织「%s」", name)).WithStatus(409)
}

// List 全部组织节点：按 sort_order、id 排序（前端按 parent_id 拼树）。
func List(s *db.Session) ([]model.Organization, error) {
	var items []model.Organization
	err := s.Select(&items, "SELECT "+model.ColsOrganization+" FROM organization ORDER BY sort_order, id")
	return items, err
}

// Get 按 id 取组织；不存在返回 (nil, nil)。
func Get(s *db.Session, id int64) (*model.Organization, error) {
	var item model.Organization
	ok, err := s.Find(&item, "SELECT "+model.ColsOrganization+" FROM organization WHERE id = ?", id)
	if err != nil || !ok {
		return nil, err
	}
	return &item, nil
}

// Resolve 按 id 取组织，不存在时返回 NOT_FOUND。
func Resolve(s *db.Session, id int64) (*model.Organization, error) {
	item, err := Get(s, id)
	if err != nil {
		return nil, err
	}
	if item == nil {
		return nil, apperr.NotFound("组织")
	}
	return item, nil
}

// Default 默认组织：新用户未指定组织时的兜底归属。
func Default(s *db.Session) (*model.Organization, error) {
	var item model.Organization
	ok, err := s.Find(&item, "SELECT "+model.ColsOrganization+" FROM organization WHERE is_default = TRUE")
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, apperr.New("ORGANIZATION_DEFAULT_MISSING", "未配置默认组织，请先在组织架构里设置默认组织").WithStatus(409)
	}
	return &item, nil
}

// ===== 树辅助 =====

func toMap(items []model.Organization) map[int64]*model.Organization {
	out := make(map[int64]*model.Organization, len(items))
	for i := range items {
		out[items[i].ID] = &items[i]
	}
	return out
}

func childrenMap(items []model.Organization) map[int64][]int64 {
	out := map[int64][]int64{}
	for i := range items {
		if items[i].ParentID != nil {
			out[*items[i].ParentID] = append(out[*items[i].ParentID], items[i].ID)
		}
	}
	return out
}

// nodeLevel 节点层级（从 1 起）：沿 parent_id 往上数；父节点缺失或成环时按当前结果封顶。
func nodeLevel(byID map[int64]*model.Organization, node *model.Organization) int64 {
	level := int64(1)
	cur := node
	visited := map[int64]bool{node.ID: true}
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

func deepestDepth(byID map[int64]*model.Organization, children map[int64][]int64, node *model.Organization) int64 {
	deepest := nodeLevel(byID, node)
	visited := map[int64]bool{node.ID: true}
	stack := subtreeIDs(children, node.ID)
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
		if l := nodeLevel(byID, cur); l > deepest {
			deepest = l
		}
	}
	return deepest
}

func maxLevelErr(msg string) error {
	return apperr.New("ORGANIZATION_MAX_LEVEL", msg).WithStatus(400)
}

// validatedNewParent 校验新上级：不能是自己或自己的子孙，移动后整棵子树不能超过 MaxLevel 层。
func validatedNewParent(byID map[int64]*model.Organization, children map[int64][]int64, node *model.Organization, parentID int64) (*model.Organization, error) {
	if parentID == node.ID {
		return nil, apperr.New("INVALID_ORGANIZATION_PARENT", "不能把组织挂到它自己下面").WithStatus(400)
	}
	parent := byID[parentID]
	if parent == nil {
		return nil, apperr.NotFound("上级组织")
	}
	shift := nodeLevel(byID, parent) + 1 - nodeLevel(byID, node)
	if deepestDepth(byID, children, node)+shift > MaxLevel {
		return nil, maxLevelErr(fmt.Sprintf("组织最多 %d 层，移到该上级后「%s」及其下级会超过 %d 层", MaxLevel, node.Name, MaxLevel))
	}
	return parent, nil
}

func siblingNameTaken(s *db.Session, parentID *int64, name string, excludeID int64) (bool, error) {
	query := "SELECT COUNT(id) FROM organization WHERE COALESCE(parent_id, 0) = ? AND name = ?"
	args := []any{parentKey(parentID), name}
	if excludeID != 0 {
		query += " AND id <> ?"
		args = append(args, excludeID)
	}
	var n int64
	if err := s.Get(&n, query, args...); err != nil {
		return false, err
	}
	return n > 0, nil
}

// clearOtherDefaults 把其它节点的默认标记清掉（默认组织唯一）。
func clearOtherDefaults(s *db.Session, keepID int64) error {
	_, err := s.Exec("UPDATE organization SET is_default = FALSE, version = version + 1, updated_at = ? WHERE is_default = TRUE AND id <> ?",
		common.UTCNow(), keepID)
	return err
}

// ===== 读模型 =====

// Read 单个组织节点（level 由整棵树计算）。
func Read(items []model.Organization, item *model.Organization) schema.OrganizationRead {
	byID := toMap(items)
	return schema.OrganizationRead{
		ID: item.ID, ParentID: item.ParentID, Name: item.Name, SortOrder: item.SortOrder,
		IsDefault: item.IsDefault, Remark: item.Remark, Level: nodeLevel(byID, item),
		CreatedAt: common.UTC(item.CreatedAt), UpdatedAt: common.UTC(item.UpdatedAt), Version: item.Version,
	}
}

// ListRead 组织列表读模型（平铺，含层级）。
func ListRead(s *db.Session) ([]schema.OrganizationRead, error) {
	items, err := List(s)
	if err != nil {
		return nil, err
	}
	byID := toMap(items)
	out := make([]schema.OrganizationRead, len(items))
	for i := range items {
		out[i] = schema.OrganizationRead{
			ID: items[i].ID, ParentID: items[i].ParentID, Name: items[i].Name, SortOrder: items[i].SortOrder,
			IsDefault: items[i].IsDefault, Remark: items[i].Remark, Level: nodeLevel(byID, &items[i]),
			CreatedAt: common.UTC(items[i].CreatedAt), UpdatedAt: common.UTC(items[i].UpdatedAt), Version: items[i].Version,
		}
	}
	return out, nil
}

// ===== 写 =====

// Create 新建组织节点。
func Create(s *db.Session, data schema.OrganizationCreate) (schema.OrganizationRead, error) {
	items, err := List(s)
	if err != nil {
		return schema.OrganizationRead{}, err
	}
	byID := toMap(items)
	if data.ParentID != nil {
		parent := byID[*data.ParentID]
		if parent == nil {
			return schema.OrganizationRead{}, apperr.NotFound("上级组织")
		}
		if nodeLevel(byID, parent) >= MaxLevel {
			return schema.OrganizationRead{}, maxLevelErr(fmt.Sprintf("组织最多 %d 层，不能再往下新增", MaxLevel))
		}
	}
	name := strings.TrimSpace(data.Name)
	if taken, err := siblingNameTaken(s, data.ParentID, name, 0); err != nil {
		return schema.OrganizationRead{}, err
	} else if taken {
		return schema.OrganizationRead{}, duplicateName(name)
	}
	now := common.UTCNow()
	if data.IsDefault {
		if _, err := s.Exec("UPDATE organization SET is_default = FALSE, version = version + 1, updated_at = ? WHERE is_default = TRUE", now); err != nil {
			return schema.OrganizationRead{}, err
		}
	}
	id, err := s.Insert("INSERT INTO organization (parent_id, name, sort_order, is_default, remark, created_at, updated_at, version) VALUES (?, ?, ?, ?, ?, ?, ?, ?)",
		data.ParentID, name, data.SortOrder, data.IsDefault, trim(data.Remark), now, now, 1)
	if err != nil {
		if db.IsDuplicate(err) {
			return schema.OrganizationRead{}, duplicateName(name)
		}
		return schema.OrganizationRead{}, err
	}
	item, err := Resolve(s, id)
	if err != nil {
		return schema.OrganizationRead{}, err
	}
	items, err = List(s)
	if err != nil {
		return schema.OrganizationRead{}, err
	}
	cache.BumpAfterCommit(s, CacheScope)
	return Read(items, item), nil
}

// Update 编辑组织（PATCH，请求体 version 乐观锁）。
func Update(s *db.Session, id int64, data schema.OrganizationUpdate) (schema.OrganizationRead, error) {
	items, err := List(s)
	if err != nil {
		return schema.OrganizationRead{}, err
	}
	byID := toMap(items)
	item := byID[id]
	if item == nil {
		return schema.OrganizationRead{}, apperr.NotFound("组织")
	}
	if err := apperr.ValidateVersion(&data.Version, item.Version); err != nil {
		return schema.OrganizationRead{}, err
	}
	// parent_id 只在请求里出现时才处理：传 null = 移为一级，不传 = 不改上级。
	reqParent := data.ParentID.Ptr()
	reparent := data.ParentID.Set && parentKey(reqParent) != parentKey(item.ParentID)
	newParentID := item.ParentID
	if reparent {
		newParentID = reqParent
		if newParentID != nil {
			if _, err := validatedNewParent(byID, childrenMap(items), item, *newParentID); err != nil {
				return schema.OrganizationRead{}, err
			}
		} else if deepestDepth(byID, childrenMap(items), item) > MaxLevel {
			return schema.OrganizationRead{}, maxLevelErr(fmt.Sprintf("组织最多 %d 层，移到一级后「%s」及其下级会超过 %d 层", MaxLevel, item.Name, MaxLevel))
		}
	}
	name := item.Name
	if data.Name != nil && strings.TrimSpace(*data.Name) != "" {
		name = strings.TrimSpace(*data.Name)
	}
	nameChanged := name != item.Name
	if reparent || nameChanged {
		if taken, err := siblingNameTaken(s, newParentID, name, item.ID); err != nil {
			return schema.OrganizationRead{}, err
		} else if taken {
			return schema.OrganizationRead{}, duplicateName(name)
		}
	}
	if data.IsDefault != nil {
		if *data.IsDefault {
			if !item.IsDefault {
				if err := clearOtherDefaults(s, item.ID); err != nil {
					return schema.OrganizationRead{}, err
				}
			}
			item.IsDefault = true
		} else if item.IsDefault {
			return schema.OrganizationRead{}, apperr.New("ORGANIZATION_IS_DEFAULT", "默认组织不能直接取消，请先把其他组织设为默认").WithStatus(409)
		}
	}
	item.ParentID = newParentID
	item.Name = name
	if data.SortOrder != nil {
		item.SortOrder = *data.SortOrder
	}
	if data.Remark != nil {
		item.Remark = trim(data.Remark)
	}
	prevVersion := item.Version
	item.Version++
	item.UpdatedAt = common.UTCNow()
	res, err := s.Exec("UPDATE organization SET parent_id = ?, name = ?, sort_order = ?, is_default = ?, remark = ?, version = ?, updated_at = ? WHERE id = ? AND version = ?",
		item.ParentID, item.Name, item.SortOrder, item.IsDefault, item.Remark, item.Version, item.UpdatedAt, item.ID, prevVersion)
	if err != nil {
		if db.IsDuplicate(err) {
			return schema.OrganizationRead{}, duplicateName(name)
		}
		return schema.OrganizationRead{}, err
	}
	if err := common.RequireVersionWrite(s, res, prevVersion, "SELECT version FROM organization WHERE id = ?", item.ID); err != nil {
		return schema.OrganizationRead{}, err
	}
	cache.BumpAfterCommit(s, CacheScope)
	return Read(items, item), nil
}

// Delete 删除组织：有子节点、有用户归属、是默认组织时不允许删除。
func Delete(s *db.Session, id int64, expectedVersion *int64) error {
	item, err := Get(s, id)
	if err != nil {
		return err
	}
	if item == nil {
		return apperr.NotFound("组织")
	}
	if err := apperr.ValidateVersion(expectedVersion, item.Version); err != nil {
		return err
	}
	if item.IsDefault {
		return apperr.New("ORGANIZATION_IS_DEFAULT", "默认组织不能删除，请先把其他组织设为默认").WithStatus(409)
	}
	var children int64
	if err := s.Get(&children, "SELECT COUNT(id) FROM organization WHERE parent_id = ?", item.ID); err != nil {
		return err
	}
	if children > 0 {
		return apperr.New("ORGANIZATION_HAS_CHILDREN", fmt.Sprintf("组织「%s」下还有下级，请先删除或移走下级", item.Name)).WithStatus(409)
	}
	var users int64
	if err := s.Get(&users, "SELECT COUNT(id) FROM app_user WHERE organization_id = ?", item.ID); err != nil {
		return err
	}
	if users > 0 {
		return apperr.New("ORGANIZATION_IN_USE", fmt.Sprintf("组织「%s」下还有 %d 个用户，请先把用户移到其他组织", item.Name, users)).WithStatus(409)
	}
	var res sql.Result
	if expectedVersion != nil {
		res, err = s.Exec("DELETE FROM organization WHERE id = ? AND version = ?", item.ID, *expectedVersion)
	} else {
		res, err = s.Exec("DELETE FROM organization WHERE id = ?", item.ID)
	}
	if err != nil {
		return err
	}
	if expectedVersion != nil {
		if err := common.RequireVersionWrite(s, res, *expectedVersion, "SELECT version FROM organization WHERE id = ?", item.ID); err != nil {
			return err
		}
	}
	cache.BumpAfterCommit(s, CacheScope)
	return nil
}
