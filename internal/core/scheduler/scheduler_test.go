package scheduler

import (
	"context"
	"path/filepath"
	"testing"

	"magpie/internal/core/db"
	"magpie/internal/model"
)

func TestSchedulerValidateAndRunNow(t *testing.T) {
	if err := ValidateCron("0 3 * * *"); err != nil {
		t.Fatalf("expected valid cron, got %v", err)
	}
	if err := ValidateCron("not a cron"); err == nil {
		t.Fatalf("expected invalid cron error")
	}

	tmpDir := t.TempDir()
	gormDB, err := db.Open(filepath.Join(tmpDir, "test.db"))
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	t.Cleanup(func() { _ = db.Close(gormDB) })

	row := model.Schedule{
		Name:     "Nightly Cleanup",
		Kind:     KindCleanupResources,
		CronExpr: "0 3 * * *",
		Enabled:  true,
	}
	gormDB.Create(&row)

	called := false
	s := New(gormDB, map[string]ActionFunc{
		KindCleanupResources: func(_ context.Context) (string, error) {
			called = true
			return "cleaned 0", nil
		},
	})

	ctx, cancel := context.WithCancel(context.Background())
	if err := s.Start(ctx); err != nil {
		cancel()
		t.Fatalf("Start failed: %v", err)
	}
	t.Cleanup(func() {
		cancel()
		s.Stop()
	})

	if next := s.NextRun(row.ID); next.IsZero() {
		t.Fatalf("expected non-zero NextRun for enabled schedule")
	}

	res, err := s.RunNow(row.ID)
	if err != nil || !called || res != "cleaned 0" {
		t.Fatalf("RunNow failed: err=%v called=%v res=%q", err, called, res)
	}
}
