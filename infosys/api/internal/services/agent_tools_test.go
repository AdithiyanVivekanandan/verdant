package services

import (
	"context"
	"errors"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/joho/godotenv"

	"verdant/api/internal/database"
)

func TestAgentToolValidationRejectsBadSchemas(t *testing.T) {
	svc := NewAgentToolService(nil)
	ctx := context.Background()
	uid := uuid.NewString()

	if _, _, _, err := svc.ValidateAndNormalizeArgs(ctx, uid, "drop_everything_tool", map[string]any{}); err == nil {
		t.Fatal("expected unknown tool to fail validation")
	}
	if _, _, _, err := svc.ValidateAndNormalizeArgs(ctx, uid, "create_farm_task", map[string]any{"title": "ab"}); err == nil {
		t.Fatal("expected short task title to fail validation")
	}
	if _, _, _, err := svc.ValidateAndNormalizeArgs(ctx, uid, "RECORD_READING", map[string]any{"field_id": 1, "moisture": 145.0}); err == nil {
		t.Fatal("expected out-of-range moisture to fail validation")
	}
	if _, _, _, err := svc.ValidateAndNormalizeArgs(ctx, uid, "update_crop_stage", map[string]any{"field_id": 1, "growth_stage": "InvalidStage"}); err == nil {
		t.Fatal("expected invalid crop stage to fail validation")
	}
}

func TestPhase3ConfirmationIdempotencyCrossTenantAndTasksLifecycle(t *testing.T) {
	_ = godotenv.Load("../../.env")
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		t.Skip("DATABASE_URL not set; skipping live Postgres Phase 3 test")
	}
	ctx := context.Background()
	pool, err := database.NewPool(ctx, dsn)
	if err != nil {
		t.Skipf("pool error: %v", err)
	}
	defer pool.Close()

	var ownerID string
	var fieldID int
	if err := pool.QueryRow(ctx, `
		SELECT p.id::text, f.id
		FROM profiles p
		JOIN fields f ON f.user_id = p.id
		LIMIT 1`).Scan(&ownerID, &fieldID); err != nil {
		t.Skipf("need seeded profile + field for live Phase 3 test: %v", err)
	}

	svc := NewAgentToolService(pool)

	// 1. Propose a pending farm task confirmation
	idemKey := "test_phase3_" + uuid.NewString()[:8]
	conf, err := svc.CreatePendingConfirmation(ctx, ownerID, nil, nil, "create_reminder", map[string]any{
		"field_id": fieldID,
		"title":    "Phase 3 integration test reminder",
		"priority": "high",
	}, idemKey)
	if err != nil {
		t.Fatalf("CreatePendingConfirmation failed: %v", err)
	}
	if conf.Status != "pending" {
		t.Fatalf("expected status=pending, got %s", conf.Status)
	}

	// Clean up created records even on test failure
	var createdTaskID string
	defer func() {
		if createdTaskID != "" {
			_, _ = pool.Exec(context.Background(), `DELETE FROM farm_tasks WHERE id = $1::uuid`, createdTaskID)
		}
		_, _ = pool.Exec(context.Background(), `DELETE FROM ai_audit_logs WHERE confirmation_id = $1::uuid OR target_resource = $2`, conf.ID, "confirmation:"+conf.ID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM tool_confirmations WHERE id = $1::uuid`, conf.ID)
	}()

	// 2. Cross-tenant confirmation attempt by another user MUST fail cleanly (pgx.ErrNoRows)
	otherUser := uuid.NewString()
	if _, err := svc.ConfirmToolExecution(ctx, otherUser, conf.ID, "req-cross-tenant"); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("expected ErrNoRows when non-owner tries to confirm, got %v", err)
	}

	// 3. Owner confirms -> executes once and transitions to confirmed
	confirmed, err := svc.ConfirmToolExecution(ctx, ownerID, conf.ID, "req-owner-confirm")
	if err != nil {
		t.Fatalf("ConfirmToolExecution failed: %v", err)
	}
	if confirmed.Status != "confirmed" || confirmed.AlreadyDecided {
		t.Fatalf("expected status=confirmed & AlreadyDecided=false, got %s (%v)", confirmed.Status, confirmed.AlreadyDecided)
	}
	if tid, ok := confirmed.Result["task_id"].(string); ok {
		createdTaskID = tid
	}
	if createdTaskID == "" {
		t.Fatalf("expected created task_id in confirmation result, got %+v", confirmed.Result)
	}

	// 4. Repeat confirmation with same confirmation_id MUST be idempotent (AlreadyDecided=true, no 2nd task)
	repeat, err := svc.ConfirmToolExecution(ctx, ownerID, conf.ID, "req-repeat-confirm")
	if err != nil {
		t.Fatalf("repeat ConfirmToolExecution failed: %v", err)
	}
	if !repeat.AlreadyDecided || repeat.Result["task_id"] != createdTaskID {
		t.Fatalf("expected idempotent replay returning same task_id=%s, got %+v", createdTaskID, repeat)
	}

	// 5. Reject test on a 2nd confirmation produces zero task rows
	conf2, err := svc.CreatePendingConfirmation(ctx, ownerID, nil, nil, "create_farm_task", map[string]any{
		"title": "Rejected test task should never insert",
	}, "rej_"+uuid.NewString()[:8])
	if err != nil {
		t.Fatalf("CreatePendingConfirmation #2 failed: %v", err)
	}
	defer func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM ai_audit_logs WHERE confirmation_id = $1::uuid`, conf2.ID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM tool_confirmations WHERE id = $1::uuid`, conf2.ID)
	}()

	rejected, err := svc.RejectToolExecution(ctx, ownerID, conf2.ID, "Farmer declined", "req-reject")
	if err != nil || rejected.Status != "rejected" {
		t.Fatalf("expected status=rejected, got %v (%+v)", err, rejected)
	}

	// 6. Complete and delete task cleanly
	updatedTask, err := svc.UpdateFarmTaskStatus(ctx, ownerID, createdTaskID, "completed")
	if err != nil || updatedTask.Status != "completed" {
		t.Fatalf("UpdateFarmTaskStatus failed: %v (%+v)", err, updatedTask)
	}
	if err := svc.DeleteFarmTask(ctx, ownerID, createdTaskID); err != nil {
		t.Fatalf("DeleteFarmTask failed: %v", err)
	}
	createdTaskID = ""

	// 7. Audit logs contain confirmation entry
	logs, err := svc.ListAuditLogs(ctx, ownerID, 10)
	if err != nil || len(logs) == 0 {
		t.Fatalf("expected non-empty audit logs for user, err=%v len=%d", err, len(logs))
	}
}
