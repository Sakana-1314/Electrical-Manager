package importjob

import (
	"strings"

	"github.com/Sakana-1314/Electrical-Manager/server/internal/db"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/service/common"
)

// InsertBatchSize 与原 service 的 INSERT_BATCH_SIZE 一致。
const InsertBatchSize = 2000

// ReplaceAllRows 全局表整表替换：DELETE 全部行 → 分批多值 INSERT → Commit。
// cols 不含 created_at（自动补当前 UTC 时间）；用于仓库 / 华星等不再按项目隔离的数据。
func ReplaceAllRows(s *db.Session, table string, cols []string, rows [][]any) error {
	if _, err := s.Exec("DELETE FROM `" + table + "`"); err != nil {
		return err
	}
	allCols := append(append([]string{}, cols...), "created_at")
	quoted := make([]string, len(allCols))
	for i, c := range allCols {
		quoted[i] = "`" + c + "`"
	}
	rowPlaceholder := "(" + common.Placeholders(len(allCols)) + ")"
	now := common.UTCNow()
	for off := 0; off < len(rows); off += InsertBatchSize {
		batch := rows[off:min(off+InsertBatchSize, len(rows))]
		var sb strings.Builder
		sb.WriteString("INSERT INTO `" + table + "` (" + strings.Join(quoted, ", ") + ") VALUES ")
		args := make([]any, 0, len(batch)*len(allCols))
		for i, r := range batch {
			if i > 0 {
				sb.WriteString(", ")
			}
			sb.WriteString(rowPlaceholder)
			args = append(args, r...)
			args = append(args, now)
		}
		if _, err := s.Exec(sb.String(), args...); err != nil {
			return err
		}
	}
	return s.Commit()
}

// ReplaceGlobalRows 整表替换全局表（无 project_id 列），cols 不含 created_at（自动补当前 UTC 时间）。
func ReplaceGlobalRows(s *db.Session, table string, cols []string, rows [][]any) error {
	if err := ReplaceGlobalRowsInTx(s, table, cols, rows); err != nil {
		return err
	}
	return s.Commit()
}

// ReplaceGlobalRowsInTx 与 ReplaceGlobalRows 相同但不提交，供同一事务内继续写其它表后统一提交。
func ReplaceGlobalRowsInTx(s *db.Session, table string, cols []string, rows [][]any) error {
	if _, err := s.Exec("DELETE FROM `" + table + "`"); err != nil {
		return err
	}
	allCols := append(append([]string{}, cols...), "created_at")
	quoted := make([]string, len(allCols))
	for i, c := range allCols {
		quoted[i] = "`" + c + "`"
	}
	rowPlaceholder := "(" + common.Placeholders(len(allCols)) + ")"
	now := common.UTCNow()
	for off := 0; off < len(rows); off += InsertBatchSize {
		batch := rows[off:min(off+InsertBatchSize, len(rows))]
		var sb strings.Builder
		sb.WriteString("INSERT INTO `" + table + "` (" + strings.Join(quoted, ", ") + ") VALUES ")
		args := make([]any, 0, len(batch)*len(allCols))
		for i, r := range batch {
			if i > 0 {
				sb.WriteString(", ")
			}
			sb.WriteString(rowPlaceholder)
			args = append(args, r...)
			args = append(args, now)
		}
		if _, err := s.Exec(sb.String(), args...); err != nil {
			return err
		}
	}
	return nil
}
