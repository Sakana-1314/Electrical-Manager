package db

import (
	"context"
	"testing"
)

func TestCommitFailureRunsAfterRollbackCallbacks(t *testing.T) {
	openTimingDB(t)

	s := NewSession(context.Background())
	if _, err := s.Exec("CREATE TEMP TABLE commit_cb_test (v INT, CONSTRAINT uq_commit_cb_test UNIQUE (v) DEFERRABLE INITIALLY DEFERRED) ON COMMIT DROP"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Exec("INSERT INTO commit_cb_test (v) VALUES (1), (1)"); err != nil {
		t.Fatal(err)
	}
	afterCommit, afterRollback := false, false
	s.AfterCommit(func() { afterCommit = true })
	s.AfterRollback(func() { afterRollback = true })
	if err := s.Commit(); err == nil {
		t.Fatal("延迟唯一约束应在提交时失败")
	}
	if afterCommit {
		t.Fatal("提交失败不应执行 AfterCommit 回调")
	}
	if !afterRollback {
		t.Fatal("提交失败应执行 AfterRollback 回调")
	}
	s.Close()
}
