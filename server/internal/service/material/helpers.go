package material

import (
	"strings"

	"github.com/shopspring/decimal"

	"github.com/Sakana-1314/Electrical-Manager/server/internal/apperr"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/db"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/jtype"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/model"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/schema"
)

// Image 是一条图片关联（按 sort_order 排序），带已加载的文件对象。
type Image struct {
	FileID    string
	SortOrder int64
	File      model.FileObject
}

// FileReads 组装图片读模型（file_read）。
func FileReads(images []Image) []schema.FileObjectRead {
	out := make([]schema.FileObjectRead, len(images))
	for i := range images {
		out[i] = schema.FileRead(&images[i].File)
	}
	return out
}

// ImageIDs 关联的文件 id（按 sort_order）。
func ImageIDs(images []Image) []string {
	out := make([]string, len(images))
	for i, img := range images {
		out[i] = img.FileID
	}
	return out
}

// scopeAnd 返回 " AND <alias>project_id = ?"：申购数据仍按项目隔离。
func scopeAnd(s *db.Session, alias string) (string, []any, error) {
	cond, args, err := s.ScopeFilter(alias)
	if err != nil {
		return "", nil, err
	}
	if cond == "1=1" {
		return "", nil, nil
	}
	return " AND " + cond, args, nil
}

// globalScopeAnd 仓库数据是全局的，不再按项目过滤。
func globalScopeAnd(_ *db.Session, _ string) (string, []any, error) {
	return "", nil, nil
}

// prefixCols 给 model.ColsXxx 的每一列加表别名前缀（兼容反引号 / 双引号两种引用风格，统一输出反引号）。
func prefixCols(cols, alias string) string {
	parts := strings.Split(cols, ",")
	for i, p := range parts {
		name := strings.Trim(strings.TrimSpace(p), "`\"")
		parts[i] = alias + "`" + name + "`"
	}
	return strings.Join(parts, ", ")
}

// Files 对应 material_service._files：按传入顺序返回文件；缺失时报 INVALID_IMAGE_ID。
func Files(s *db.Session, imageIDs []string) ([]model.FileObject, error) {
	if len(imageIDs) == 0 {
		return []model.FileObject{}, nil
	}
	var files []model.FileObject
	if err := s.SelectIn(&files, "SELECT "+model.ColsFileObject+" FROM file_object WHERE id IN (?)", imageIDs); err != nil {
		return nil, err
	}
	byID := make(map[string]model.FileObject, len(files))
	for _, f := range files {
		byID[f.ID] = f
	}
	missing := []string{}
	for _, id := range imageIDs {
		if _, ok := byID[id]; !ok {
			missing = append(missing, id)
		}
	}
	if len(missing) > 0 {
		return nil, apperr.New("INVALID_IMAGE_ID", "图片不存在").WithDetails(apperr.D{"file_ids": missing})
	}
	out := make([]model.FileObject, len(imageIDs))
	for i, id := range imageIDs {
		out[i] = byID[id]
	}
	return out, nil
}

func imagesFromFiles(files []model.FileObject) []Image {
	out := make([]Image, len(files))
	for i, f := range files {
		out[i] = Image{FileID: f.ID, SortOrder: int64(i), File: f}
	}
	return out
}

type imageRow struct {
	OwnerID   int64 `db:"link_owner_id"`
	SortOrder int64 `db:"link_sort_order"`
	model.FileObject
}

// loadImages 一次 IN 查询加载多个主体的图片（selectin，按 sort_order）。
func loadImages(s *db.Session, table, ownerCol string, ownerIDs []int64) (map[int64][]Image, error) {
	out := map[int64][]Image{}
	if len(ownerIDs) == 0 {
		return out, nil
	}
	var rows []imageRow
	// 关联行按 owner id 读取：owner id 全局唯一，申购 / 仓库图片都不需要再按项目过滤。
	q := "SELECT i.`" + ownerCol + "` AS link_owner_id, i.sort_order AS link_sort_order, " + prefixCols(model.ColsFileObject, "f.") +
		" FROM `" + table + "` i JOIN file_object f ON f.id = i.file_id WHERE i.`" + ownerCol + "` IN (?)" +
		" ORDER BY i.`" + ownerCol + "`, i.sort_order"
	args := make([]any, len(ownerIDs))
	for i, id := range ownerIDs {
		args[i] = id
	}
	if err := s.SelectIn(&rows, q, args...); err != nil {
		return nil, err
	}
	for _, r := range rows {
		out[r.OwnerID] = append(out[r.OwnerID], Image{FileID: r.FileObject.ID, SortOrder: r.SortOrder, File: r.FileObject})
	}
	return out, nil
}

// replaceImages 整表替换图片关联。申购图片表仍带 project_id，仓库图片表已全局化。
func replaceImages(s *db.Session, table, ownerCol string, ownerID int64, files []model.FileObject) error {
	if table == "purchase_material_image" {
		pid, err := s.ProjectID()
		if err != nil {
			return err
		}
		if _, err := s.Exec("DELETE FROM `"+table+"` WHERE `"+ownerCol+"` = ? AND project_id = ?", ownerID, pid); err != nil {
			return err
		}
		return insertImages(s, table, ownerCol, ownerID, files)
	}
	if _, err := s.Exec("DELETE FROM `"+table+"` WHERE `"+ownerCol+"` = ?", ownerID); err != nil {
		return err
	}
	return insertImages(s, table, ownerCol, ownerID, files)
}

func insertImages(s *db.Session, table, ownerCol string, ownerID int64, files []model.FileObject) error {
	if len(files) == 0 {
		return nil
	}
	if table == "purchase_material_image" {
		pid, err := s.ProjectID()
		if err != nil {
			return err
		}
		values := make([]string, len(files))
		args := make([]any, 0, len(files)*4)
		for i, f := range files {
			values[i] = "(?, ?, ?, ?)"
			args = append(args, ownerID, f.ID, i, pid)
		}
		_, err = s.Exec("INSERT INTO `"+table+"` (`"+ownerCol+"`, file_id, sort_order, project_id) VALUES "+strings.Join(values, ", "), args...)
		return err
	}
	values := make([]string, len(files))
	args := make([]any, 0, len(files)*3)
	for i, f := range files {
		values[i] = "(?, ?, ?)"
		args = append(args, ownerID, f.ID, i)
	}
	_, err := s.Exec("INSERT INTO `"+table+"` (`"+ownerCol+"`, file_id, sort_order) VALUES "+strings.Join(values, ", "), args...)
	return err
}

// pyDecStr 等价 Python str(Decimal)：保留原始小数位（"5.0" 仍是 "5.0"）。
func pyDecStr(d jtype.Decimal) string {
	if exp := d.Exponent(); exp < 0 {
		return d.StringFixed(-exp)
	}
	return d.Decimal.String()
}

var zero = jtype.Decimal{Decimal: decimal.Zero}

func emptyToNil(p *string) *string {
	if p == nil || *p == "" {
		return nil
	}
	return p
}
