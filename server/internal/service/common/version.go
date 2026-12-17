package common

import (
	"database/sql"

	"github.com/Sakana-1314/Electrical-Manager/server/internal/apperr"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/db"
)

// RequireVersionWrite 检查带 version 条件的 UPDATE/DELETE 是否命中一行。
// 0 行时用 currentQuery（SELECT version FROM ... WHERE ...）回查当前版本并返回 409 VERSION_CONFLICT；
// 行已不存在返回 NOT_FOUND。currentQuery 必须是调用方固定的常量 SQL，不能拼接用户输入。
func RequireVersionWrite(s *db.Session, res sql.Result, expected int64, currentQuery string, args ...any) error {
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n > 0 {
		return nil
	}
	var actual int64
	ok, err := s.Find(&actual, currentQuery, args...)
	if err != nil {
		return err
	}
	if !ok {
		return apperr.NotFound("数据")
	}
	return apperr.VersionConflict(expected, actual)
}
