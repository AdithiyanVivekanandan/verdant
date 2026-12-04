package database

import (
	"context"
	_ "embed"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
)

//go:embed migrations/001_farm_brief.sql
var farmBriefMigrationSQL string

//go:embed migrations/002_knowledge_base.sql
var knowledgeBaseMigrationSQL string

//go:embed migrations/003_conversations_memory.sql
var conversationsMemoryMigrationSQL string

//go:embed migrations/004_phase3_tasks_confirmations_audit.sql
var phase3TasksConfirmationsAuditSQL string

//go:embed migrations/005_phase4_agronomy_soil_crops.sql
var phase4AgronomySoilCropsSQL string

//go:embed migrations/006_phase5_vision_diagnoses.sql
var phase5VisionDiagnosesSQL string

//go:embed migrations/007_milestone1_sensors_weather_snapshots.sql
var milestone1SensorsWeatherSQL string

//go:embed migrations/008_phase7_continuous_ops.sql
var phase7ContinuousOpsSQL string

//go:embed migrations/009_decision_history.sql
var decisionHistorySQL string

// EnsureSchema applies idempotent schema migrations required by Verdant features
// such as Farm Brief tables, the Phase 1 agricultural knowledge & RAG schema,
// Phase 2 persistent conversations/memory/RLS, Phase 3 tasks/confirmations/audit logs,
// Phase 4 soil analyses & crop lifecycle tables, and Phase 5 vision diagnoses.
func EnsureSchema(ctx context.Context, pool *pgxpool.Pool) error {
	if pool == nil {
		return nil
	}
	migrations := []struct {
		name string
		sql  string
	}{
		{name: "001_farm_brief", sql: farmBriefMigrationSQL},
		{name: "002_knowledge_base", sql: knowledgeBaseMigrationSQL},
		{name: "003_conversations_memory", sql: conversationsMemoryMigrationSQL},
		{name: "004_phase3_tasks_confirmations_audit", sql: phase3TasksConfirmationsAuditSQL},
		{name: "005_phase4_agronomy_soil_crops", sql: phase4AgronomySoilCropsSQL},
		{name: "006_phase5_vision_diagnoses", sql: phase5VisionDiagnosesSQL},
		{name: "007_milestone1_sensors_weather_snapshots", sql: milestone1SensorsWeatherSQL},
		{name: "008_phase7_continuous_ops", sql: phase7ContinuousOpsSQL},
		{name: "009_decision_history", sql: decisionHistorySQL},
	}
	for _, m := range migrations {
		if _, err := pool.Exec(ctx, m.sql); err != nil {
			return fmt.Errorf("apply %s migration: %w", m.name, err)
		}
	}
	return nil
}
