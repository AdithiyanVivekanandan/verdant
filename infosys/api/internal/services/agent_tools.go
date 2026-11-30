package services

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// ToolValidationError represents schema / ownership validation rejections cleanly mapped to HTTP 400/422.
type ToolValidationError struct {
	Message string
}

func (e *ToolValidationError) Error() string { return e.Message }

var AllowedAgentTools = map[string]bool{
	"create_farm_task":       true,
	"create_reminder":        true,
	"create_watering_plan":   true,
	"save_field_observation": true,
	"update_crop_stage":      true,
	"generate_farm_report":   true,
	"RECORD_READING":         true,
	"LOG_IRRIGATION":         true,
	"ACCEPT_SCHEDULE":        true,
	"CANCEL_SCHEDULE":        true,
}

var AllowedCropStages = map[string]string{
	"initial":     "Initial",
	"germination": "Initial",
	"seedling":    "Initial",
	"vegetative":  "Vegetative",
	"tillering":   "Tillering",
	"flowering":   "Flowering",
	"fruiting":    "Fruiting",
	"maturity":    "Maturity",
	"harvest":     "Harvest",
	"ripening":    "Maturity",
}

type FarmTask struct {
	ID              string         `json:"id"`
	UserID          string         `json:"user_id"`
	FieldID         *int           `json:"field_id,omitempty"`
	FieldName       string         `json:"field_name,omitempty"`
	ConversationID  *string        `json:"conversation_id,omitempty"`
	SourceMessageID *string        `json:"source_message_id,omitempty"`
	Title           string         `json:"title"`
	TaskType        string         `json:"task_type"`
	Priority        string         `json:"priority"`
	DueAt           *time.Time     `json:"due_at,omitempty"`
	Status          string         `json:"status"`
	Notes           string         `json:"notes"`
	Metadata        map[string]any `json:"metadata,omitempty"`
	CompletedAt     *time.Time     `json:"completed_at,omitempty"`
	CreatedAt       time.Time      `json:"created_at"`
	UpdatedAt       time.Time      `json:"updated_at"`
}

type ToolConfirmation struct {
	ID             string         `json:"id"`
	UserID         string         `json:"user_id"`
	ConversationID *string        `json:"conversation_id,omitempty"`
	MessageID      *string        `json:"message_id,omitempty"`
	ToolName       string         `json:"tool_name"`
	Args           map[string]any `json:"args"`
	PreviewSummary string         `json:"preview_summary"`
	TargetResource string         `json:"target_resource"`
	IdempotencyKey string         `json:"idempotency_key"`
	Status         string         `json:"status"`
	Result         map[string]any `json:"result,omitempty"`
	ErrorMessage   string         `json:"error_message,omitempty"`
	ExpiresAt      time.Time      `json:"expires_at"`
	DecidedAt      *time.Time     `json:"decided_at,omitempty"`
	CreatedAt      time.Time      `json:"created_at"`
	AlreadyDecided bool           `json:"already_decided,omitempty"`
}

type AIAuditEntry struct {
	ID             int64     `json:"id"`
	UserID         string    `json:"user_id"`
	RequestID      string    `json:"request_id"`
	ConversationID *string   `json:"conversation_id,omitempty"`
	RouteTier      string    `json:"route_tier"`
	Intent         string    `json:"intent"`
	ActionType     string    `json:"action_type"`
	TargetResource string    `json:"target_resource"`
	ProviderUsed   string    `json:"provider_used"`
	ConfirmationID *string   `json:"confirmation_id,omitempty"`
	Status         string    `json:"status"`
	Detail         string    `json:"detail"`
	LatencyMs      int       `json:"latency_ms"`
	CreatedAt      time.Time `json:"created_at"`
}

type AgentToolService struct {
	pool *pgxpool.Pool
}

func NewAgentToolService(pool *pgxpool.Pool) *AgentToolService {
	return &AgentToolService{pool: pool}
}

func newIdempotencyToken(prefix string) string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return prefix + "_" + hex.EncodeToString(b)
}

// LogAudit writes a persistent security/telemetry ledger entry to ai_audit_logs.
func (s *AgentToolService) LogAudit(ctx context.Context, entry AIAuditEntry) {
	if s == nil || s.pool == nil || strings.TrimSpace(entry.UserID) == "" {
		return
	}
	if strings.TrimSpace(entry.RequestID) == "" {
		entry.RequestID = newIdempotencyToken("req")
	}
	if strings.TrimSpace(entry.Status) == "" {
		entry.Status = "ok"
	}
	_, _ = s.pool.Exec(ctx, `
		INSERT INTO ai_audit_logs (
			user_id, request_id, conversation_id, route_tier, intent,
			action_type, target_resource, provider_used, confirmation_id, status, detail, latency_ms
		) VALUES (
			$1::uuid, $2, NULLIF($3,'')::uuid, $4, $5, $6, $7, $8, NULLIF($9,'')::uuid, $10, $11, $12
		)`,
		entry.UserID, entry.RequestID, ptrStr(entry.ConversationID),
		entry.RouteTier, entry.Intent, entry.ActionType, entry.TargetResource,
		entry.ProviderUsed, ptrStr(entry.ConfirmationID), entry.Status, entry.Detail, entry.LatencyMs,
	)
}

func ptrStr(p *string) string {
	if p == nil {
		return ""
	}
	return strings.TrimSpace(*p)
}

// ListAuditLogs lists recent AI & write-action audit entries scoped strictly to userID.
func (s *AgentToolService) ListAuditLogs(ctx context.Context, userID string, limit int) ([]AIAuditEntry, error) {
	if s.pool == nil {
		return nil, nil
	}
	if limit <= 0 || limit > 100 {
		limit = 40
	}
	rows, err := s.pool.Query(ctx, `
		SELECT id, user_id::text, request_id, conversation_id::text, route_tier, intent,
		       action_type, target_resource, provider_used, confirmation_id::text, status, detail, latency_ms, created_at
		FROM ai_audit_logs
		WHERE user_id = $1::uuid
		ORDER BY created_at DESC
		LIMIT $2`, userID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []AIAuditEntry
	for rows.Next() {
		var item AIAuditEntry
		if err := rows.Scan(
			&item.ID, &item.UserID, &item.RequestID, &item.ConversationID,
			&item.RouteTier, &item.Intent, &item.ActionType, &item.TargetResource,
			&item.ProviderUsed, &item.ConfirmationID, &item.Status, &item.Detail,
			&item.LatencyMs, &item.CreatedAt,
		); err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

// ValidateAndNormalizeArgs validates schema types, ranges, enums, and owner field_id bounds.
func (s *AgentToolService) ValidateAndNormalizeArgs(ctx context.Context, userID, toolName string, rawArgs map[string]any) (map[string]any, string, string, error) {
	if !AllowedAgentTools[toolName] {
		return nil, "", "", &ToolValidationError{Message: fmt.Sprintf("unsupported agent tool: %s", toolName)}
	}
	args := map[string]any{}
	for k, v := range rawArgs {
		args[k] = v
	}

	resolveOwnedField := func(required bool) (int, string, error) {
		fid, ok := asInt(args["field_id"])
		if !ok || fid <= 0 {
			if required {
				return 0, "", &ToolValidationError{Message: "a valid owned field_id is required"}
			}
			return 0, "", nil
		}
		if s.pool == nil {
			return fid, fmt.Sprintf("Field #%d", fid), nil
		}
		var name string
		err := s.pool.QueryRow(ctx, `SELECT field_name FROM fields WHERE id = $1 AND user_id = $2::uuid`, fid, userID).Scan(&name)
		if errors.Is(err, pgx.ErrNoRows) {
			return 0, "", &ToolValidationError{Message: fmt.Sprintf("field %d not found for this farmer account", fid)}
		}
		if err != nil {
			return 0, "", err
		}
		args["field_id"] = fid
		args["field_name"] = name
		return fid, name, nil
	}

	switch toolName {
	case "create_farm_task", "create_reminder":
		title := strings.TrimSpace(asString(args["title"]))
		if len(title) < 3 || len(title) > 160 {
			return nil, "", "", &ToolValidationError{Message: "title must be between 3 and 160 characters"}
		}
		fid, fname, err := resolveOwnedField(false)
		if err != nil {
			return nil, "", "", err
		}
		taskType := strings.ToLower(strings.TrimSpace(asString(args["task_type"])))
		if toolName == "create_reminder" {
			taskType = "reminder"
		} else if taskType == "" {
			taskType = "general"
		}
		switch taskType {
		case "general", "irrigation", "scouting", "fertilizer", "reminder", "observation", "maintenance":
		default:
			return nil, "", "", &ToolValidationError{Message: "invalid task_type"}
		}
		priority := strings.ToLower(strings.TrimSpace(asString(args["priority"])))
		if priority == "" {
			priority = "normal"
		}
		switch priority {
		case "low", "normal", "high", "urgent":
		default:
			return nil, "", "", &ToolValidationError{Message: "invalid priority"}
		}
		if dueRaw := strings.TrimSpace(asString(args["due_at"])); dueRaw != "" {
			parsedDue, err := parseFlexibleTime(dueRaw)
			if err != nil {
				return nil, "", "", &ToolValidationError{Message: "due_at must be a valid ISO timestamp or YYYY-MM-DD date"}
			}
			args["due_at"] = parsedDue.UTC().Format(time.RFC3339)
		}
		args["title"] = title
		args["task_type"] = taskType
		args["priority"] = priority
		args["notes"] = strings.TrimSpace(asString(args["notes"]))
		target := "farm_tasks"
		preview := fmt.Sprintf("Create %s: %q", taskType, title)
		if fid > 0 {
			target = fmt.Sprintf("field:%d", fid)
			preview += fmt.Sprintf(" for %s", fname)
		}
		return args, target, preview, nil

	case "create_watering_plan":
		fid, fname, err := resolveOwnedField(true)
		if err != nil {
			return nil, "", "", err
		}
		vol, hasVol := asFloat(args["volume_litres"])
		depth, hasDepth := asFloat(args["depth_mm"])
		if !hasVol && !hasDepth {
			return nil, "", "", &ToolValidationError{Message: "either volume_litres or depth_mm is required"}
		}
		if hasVol && (math.IsNaN(vol) || vol <= 0 || vol > 2000000) {
			return nil, "", "", &ToolValidationError{Message: "volume_litres must be between 1 and 2,000,000"}
		}
		if hasDepth && (math.IsNaN(depth) || depth <= 0 || depth > 200) {
			return nil, "", "", &ToolValidationError{Message: "depth_mm must be between 1 and 200"}
		}
		schedDate := time.Now().Format("2006-01-02")
		if rawDate := strings.TrimSpace(asString(args["scheduled_date"])); rawDate != "" {
			t, err := time.Parse("2006-01-02", rawDate)
			if err != nil {
				return nil, "", "", &ToolValidationError{Message: "scheduled_date must be YYYY-MM-DD"}
			}
			schedDate = t.Format("2006-01-02")
		}
		args["scheduled_date"] = schedDate
		if hasVol {
			args["volume_litres"] = math.Round(vol*10) / 10
		}
		if hasDepth {
			args["depth_mm"] = math.Round(depth*10) / 10
		}
		preview := fmt.Sprintf("Create watering schedule for %s on %s", fname, schedDate)
		if hasVol {
			preview += fmt.Sprintf(" (%.0f L)", vol)
		} else if hasDepth {
			preview += fmt.Sprintf(" (%.1f mm)", depth)
		}
		return args, fmt.Sprintf("field:%d", fid), preview, nil

	case "save_field_observation":
		fid, fname, err := resolveOwnedField(true)
		if err != nil {
			return nil, "", "", err
		}
		obs := strings.TrimSpace(asString(args["observation"]))
		if len(obs) < 3 || len(obs) > 500 {
			return nil, "", "", &ToolValidationError{Message: "observation must be between 3 and 500 characters"}
		}
		if mPct, ok := asFloat(args["moisture_pct"]); ok {
			if math.IsNaN(mPct) || mPct < 0 || mPct > 100 {
				return nil, "", "", &ToolValidationError{Message: "moisture_pct must be between 0 and 100"}
			}
			args["moisture_pct"] = math.Round(mPct*10) / 10
		}
		args["observation"] = obs
		return args, fmt.Sprintf("field:%d", fid), fmt.Sprintf("Save observation for %s: %q", fname, obs), nil

	case "update_crop_stage":
		fid, fname, err := resolveOwnedField(true)
		if err != nil {
			return nil, "", "", err
		}
		rawStage := strings.ToLower(strings.TrimSpace(asString(args["growth_stage"])))
		normStage, ok := AllowedCropStages[rawStage]
		if !ok {
			return nil, "", "", &ToolValidationError{Message: "growth_stage must be one of Initial, Vegetative, Tillering, Flowering, Fruiting, Maturity, Harvest"}
		}
		args["growth_stage"] = normStage
		return args, fmt.Sprintf("field:%d", fid), fmt.Sprintf("Update %s crop stage to %s", fname, normStage), nil

	case "generate_farm_report":
		fid, fname, err := resolveOwnedField(false)
		if err != nil {
			return nil, "", "", err
		}
		days, ok := asInt(args["period_days"])
		if !ok || days <= 0 {
			days = 30
		}
		if days < 1 || days > 90 {
			return nil, "", "", &ToolValidationError{Message: "period_days must be between 1 and 90"}
		}
		title := strings.TrimSpace(asString(args["title"]))
		if title == "" {
			if fid > 0 {
				title = fmt.Sprintf("%s %d-Day Agronomic Report", fname, days)
			} else {
				title = fmt.Sprintf("Farm %d-Day Operations Report", days)
			}
		}
		args["period_days"] = days
		args["title"] = title
		target := "farm_reports"
		if fid > 0 {
			target = fmt.Sprintf("field:%d", fid)
		}
		return args, target, fmt.Sprintf("Generate %s", title), nil

	case "RECORD_READING":
		fid, fname, err := resolveOwnedField(true)
		if err != nil {
			return nil, "", "", err
		}
		mPct, ok := asFloat(args["moisture"])
		if !ok || math.IsNaN(mPct) || mPct < 0 || mPct > 100 {
			return nil, "", "", &ToolValidationError{Message: "moisture reading must be between 0 and 100%"}
		}
		args["moisture"] = math.Round(mPct*10) / 10
		return args, fmt.Sprintf("field:%d", fid), fmt.Sprintf("Record %.1f%% moisture reading for %s", mPct, fname), nil

	case "LOG_IRRIGATION":
		fid, fname, err := resolveOwnedField(true)
		if err != nil {
			return nil, "", "", err
		}
		vol, ok := asFloat(args["volume"])
		if !ok || math.IsNaN(vol) || vol <= 0 || vol > 2000000 {
			return nil, "", "", &ToolValidationError{Message: "irrigation volume must be positive"}
		}
		args["volume"] = math.Round(vol*10) / 10
		return args, fmt.Sprintf("field:%d", fid), fmt.Sprintf("Log %.0f L watering event for %s", vol, fname), nil

	case "ACCEPT_SCHEDULE", "CANCEL_SCHEDULE":
		sid, ok := asInt(args["schedule_id"])
		if !ok || sid <= 0 {
			fid, fname, err := resolveOwnedField(true)
			if err != nil {
				return nil, "", "", err
			}
			args["field_id"] = fid
			verb := "Accept"
			if toolName == "CANCEL_SCHEDULE" {
				verb = "Skip"
			}
			return args, fmt.Sprintf("field:%d", fid), fmt.Sprintf("%s active watering schedule for %s", verb, fname), nil
		}
		var owned int
		if s.pool != nil {
			err := s.pool.QueryRow(ctx, `SELECT id FROM irrigation_schedules WHERE id = $1 AND user_id = $2::uuid`, sid, userID).Scan(&owned)
			if errors.Is(err, pgx.ErrNoRows) {
				return nil, "", "", &ToolValidationError{Message: "schedule not found for this farmer account"}
			}
			if err != nil {
				return nil, "", "", err
			}
		}
		args["schedule_id"] = sid
		return args, fmt.Sprintf("schedule:%d", sid), fmt.Sprintf("%s irrigation schedule #%d", toolName, sid), nil
	}

	return nil, "", "", &ToolValidationError{Message: "unhandled tool"}
}

// CreatePendingConfirmation validates arguments and stores a pending confirmation awaiting explicit farmer POST.
func (s *AgentToolService) CreatePendingConfirmation(
	ctx context.Context,
	userID string,
	convID *string,
	messageID *string,
	toolName string,
	rawArgs map[string]any,
	idempotencyKey string,
) (*ToolConfirmation, error) {
	if s == nil || s.pool == nil {
		return nil, errors.New("database unavailable")
	}
	normArgs, target, preview, err := s.ValidateAndNormalizeArgs(ctx, userID, toolName, rawArgs)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(idempotencyKey) == "" {
		idempotencyKey = newIdempotencyToken("act")
	}
	argsJSON, _ := json.Marshal(normArgs)

	var item ToolConfirmation
	var rawArgsOut, rawResOut []byte
	err = s.pool.QueryRow(ctx, `
		INSERT INTO tool_confirmations (
			user_id, conversation_id, message_id, tool_name, args_json,
			preview_summary, target_resource, idempotency_key, status
		) VALUES (
			$1::uuid, NULLIF($2,'')::uuid, NULLIF($3,'')::uuid, $4, $5::jsonb, $6, $7, $8, 'pending'
		)
		ON CONFLICT (user_id, idempotency_key) DO UPDATE SET tool_name = EXCLUDED.tool_name
		RETURNING id::text, user_id::text, conversation_id::text, message_id::text, tool_name,
		          args_json, preview_summary, target_resource, idempotency_key, status,
		          result_json, error_message, expires_at, decided_at, created_at`,
		userID, ptrStr(convID), ptrStr(messageID), toolName, string(argsJSON),
		preview, target, idempotencyKey,
	).Scan(
		&item.ID, &item.UserID, &item.ConversationID, &item.MessageID, &item.ToolName,
		&rawArgsOut, &item.PreviewSummary, &item.TargetResource, &item.IdempotencyKey, &item.Status,
		&rawResOut, &item.ErrorMessage, &item.ExpiresAt, &item.DecidedAt, &item.CreatedAt,
	)
	if err != nil {
		return nil, err
	}
	_ = json.Unmarshal(rawArgsOut, &item.Args)
	_ = json.Unmarshal(rawResOut, &item.Result)
	return &item, nil
}

// ListConfirmations lists recent confirmation requests owned by userID.
func (s *AgentToolService) ListConfirmations(ctx context.Context, userID, statusFilter string, limit int) ([]ToolConfirmation, error) {
	if s.pool == nil {
		return nil, nil
	}
	if limit <= 0 || limit > 50 {
		limit = 20
	}
	rows, err := s.pool.Query(ctx, `
		SELECT id::text, user_id::text, conversation_id::text, message_id::text, tool_name,
		       args_json, preview_summary, target_resource, idempotency_key, status,
		       result_json, error_message, expires_at, decided_at, created_at
		FROM tool_confirmations
		WHERE user_id = $1::uuid AND ($2::text = '' OR status = $2::text)
		ORDER BY created_at DESC
		LIMIT $3`, userID, strings.TrimSpace(statusFilter), limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ToolConfirmation
	for rows.Next() {
		var item ToolConfirmation
		var rawArgs, rawRes []byte
		if err := rows.Scan(
			&item.ID, &item.UserID, &item.ConversationID, &item.MessageID, &item.ToolName,
			&rawArgs, &item.PreviewSummary, &item.TargetResource, &item.IdempotencyKey, &item.Status,
			&rawRes, &item.ErrorMessage, &item.ExpiresAt, &item.DecidedAt, &item.CreatedAt,
		); err != nil {
			return nil, err
		}
		_ = json.Unmarshal(rawArgs, &item.Args)
		_ = json.Unmarshal(rawRes, &item.Result)
		out = append(out, item)
	}
	return out, rows.Err()
}

// ConfirmToolExecution verifies ownership, expiry, and single-execution idempotency inside a DB tx
// before mutating farm state and recording an immutable audit entry.
func (s *AgentToolService) ConfirmToolExecution(ctx context.Context, userID, confirmationID, requestID string) (*ToolConfirmation, error) {
	t0 := time.Now()
	if s == nil || s.pool == nil {
		return nil, errors.New("database unavailable")
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	var item ToolConfirmation
	var rawArgs, rawRes []byte
	err = tx.QueryRow(ctx, `
		SELECT id::text, user_id::text, conversation_id::text, message_id::text, tool_name,
		       args_json, preview_summary, target_resource, idempotency_key, status,
		       result_json, error_message, expires_at, decided_at, created_at
		FROM tool_confirmations
		WHERE id = $1::uuid AND user_id = $2::uuid
		FOR UPDATE`, confirmationID, userID).Scan(
		&item.ID, &item.UserID, &item.ConversationID, &item.MessageID, &item.ToolName,
		&rawArgs, &item.PreviewSummary, &item.TargetResource, &item.IdempotencyKey, &item.Status,
		&rawRes, &item.ErrorMessage, &item.ExpiresAt, &item.DecidedAt, &item.CreatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		s.LogAudit(ctx, AIAuditEntry{
			UserID: userID, RequestID: requestID, RouteTier: "agent_action",
			ActionType: "confirm_missing_or_unauthorized", TargetResource: "confirmation:" + confirmationID,
			Status: "denied", Detail: "confirmation not found for authenticated user", LatencyMs: int(time.Since(t0).Milliseconds()),
		})
		return nil, pgx.ErrNoRows
	}
	if err != nil {
		return nil, err
	}
	_ = json.Unmarshal(rawArgs, &item.Args)
	_ = json.Unmarshal(rawRes, &item.Result)

	if item.Status == "confirmed" {
		item.AlreadyDecided = true
		return &item, nil
	}
	if item.Status != "pending" {
		return nil, &ToolValidationError{Message: fmt.Sprintf("confirmation is already %s", item.Status)}
	}
	if time.Now().After(item.ExpiresAt) {
		_, _ = tx.Exec(ctx, `UPDATE tool_confirmations SET status='expired', decided_at=NOW() WHERE id=$1::uuid`, item.ID)
		_ = tx.Commit(ctx)
		return nil, &ToolValidationError{Message: "confirmation has expired; please generate a fresh preview"}
	}

	resultMap, execErr := s.executeToolInTx(ctx, tx, userID, &item)
	if execErr != nil {
		_, _ = tx.Exec(ctx, `UPDATE tool_confirmations SET status='failed', error_message=$2, decided_at=NOW() WHERE id=$1::uuid`, item.ID, execErr.Error())
		_ = tx.Commit(ctx)
		s.LogAudit(ctx, AIAuditEntry{
			UserID: userID, RequestID: requestID, ConversationID: item.ConversationID,
			RouteTier: "agent_action", ActionType: item.ToolName, TargetResource: item.TargetResource,
			ConfirmationID: &item.ID, Status: "failed", Detail: execErr.Error(), LatencyMs: int(time.Since(t0).Milliseconds()),
		})
		return nil, execErr
	}

	resJSON, _ := json.Marshal(resultMap)
	var decidedAt time.Time
	if err := tx.QueryRow(ctx, `
		UPDATE tool_confirmations
		SET status = 'confirmed', result_json = $2::jsonb, decided_at = NOW()
		WHERE id = $1::uuid
		RETURNING decided_at`, item.ID, string(resJSON)).Scan(&decidedAt); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}

	item.Status = "confirmed"
	item.Result = resultMap
	item.DecidedAt = &decidedAt

	s.LogAudit(ctx, AIAuditEntry{
		UserID: userID, RequestID: requestID, ConversationID: item.ConversationID,
		RouteTier: "agent_action", ActionType: item.ToolName, TargetResource: item.TargetResource,
		ConfirmationID: &item.ID, Status: "confirmed", Detail: item.PreviewSummary, LatencyMs: int(time.Since(t0).Milliseconds()),
	})
	return &item, nil
}

// RejectToolExecution cancels a pending confirmation without executing any DB mutation.
func (s *AgentToolService) RejectToolExecution(ctx context.Context, userID, confirmationID, reason, requestID string) (*ToolConfirmation, error) {
	t0 := time.Now()
	if s == nil || s.pool == nil {
		return nil, errors.New("database unavailable")
	}
	var item ToolConfirmation
	var rawArgs, rawRes []byte
	err := s.pool.QueryRow(ctx, `
		UPDATE tool_confirmations
		SET status = CASE WHEN status = 'pending' THEN 'rejected' ELSE status END,
		    error_message = CASE WHEN status = 'pending' THEN $3::text ELSE error_message END,
		    decided_at = COALESCE(decided_at, NOW())
		WHERE id = $1::uuid AND user_id = $2::uuid
		RETURNING id::text, user_id::text, conversation_id::text, message_id::text, tool_name,
		          args_json, preview_summary, target_resource, idempotency_key, status,
		          result_json, error_message, expires_at, decided_at, created_at`,
		confirmationID, userID, strings.TrimSpace(reason),
	).Scan(
		&item.ID, &item.UserID, &item.ConversationID, &item.MessageID, &item.ToolName,
		&rawArgs, &item.PreviewSummary, &item.TargetResource, &item.IdempotencyKey, &item.Status,
		&rawRes, &item.ErrorMessage, &item.ExpiresAt, &item.DecidedAt, &item.CreatedAt,
	)
	if err != nil {
		return nil, err
	}
	_ = json.Unmarshal(rawArgs, &item.Args)
	_ = json.Unmarshal(rawRes, &item.Result)

	s.LogAudit(ctx, AIAuditEntry{
		UserID: userID, RequestID: requestID, ConversationID: item.ConversationID,
		RouteTier: "agent_action", ActionType: item.ToolName, TargetResource: item.TargetResource,
		ConfirmationID: &item.ID, Status: "rejected", Detail: strings.TrimSpace(reason), LatencyMs: int(time.Since(t0).Milliseconds()),
	})
	return &item, nil
}

func (s *AgentToolService) executeToolInTx(ctx context.Context, tx pgx.Tx, userID string, conf *ToolConfirmation) (map[string]any, error) {
	args := conf.Args
	fid, hasField := asInt(args["field_id"])
	if hasField && fid > 0 {
		var check int
		if err := tx.QueryRow(ctx, `SELECT id FROM fields WHERE id=$1 AND user_id=$2::uuid`, fid, userID).Scan(&check); err != nil {
			return nil, &ToolValidationError{Message: "field ownership verification failed"}
		}
	}

	switch conf.ToolName {
	case "create_farm_task", "create_reminder":
		var duePtr *time.Time
		if raw := strings.TrimSpace(asString(args["due_at"])); raw != "" {
			if t, err := parseFlexibleTime(raw); err == nil {
				duePtr = &t
			}
		}
		metaJSON, _ := json.Marshal(map[string]any{
			"confirmation_id": conf.ID,
			"source":          "verdant_agent",
		})
		var fidPtr *int
		if hasField && fid > 0 {
			fidPtr = &fid
		}
		var taskID string
		err := tx.QueryRow(ctx, `
			INSERT INTO farm_tasks (
				user_id, field_id, conversation_id, source_message_id, title,
				task_type, priority, due_at, status, notes, metadata
			) VALUES (
				$1::uuid, $2, NULLIF($3,'')::uuid, NULLIF($4,'')::uuid, $5, $6, $7, $8, 'pending', $9, $10::jsonb
			) RETURNING id::text`,
			userID, fidPtr, ptrStr(conf.ConversationID), ptrStr(conf.MessageID),
			asString(args["title"]), asString(args["task_type"]), asString(args["priority"]),
			duePtr, asString(args["notes"]), string(metaJSON),
		).Scan(&taskID)
		if err != nil {
			return nil, err
		}
		return map[string]any{
			"task_id":   taskID,
			"title":     asString(args["title"]),
			"task_type": asString(args["task_type"]),
			"status":    "pending",
		}, nil

	case "create_watering_plan":
		vol, _ := asFloat(args["volume_litres"])
		depth, _ := asFloat(args["depth_mm"])
		durMin := 0.0
		if vol > 0 {
			durMin = math.Round((vol/60.0)*10) / 10
		}
		schedDate := asString(args["scheduled_date"])
		if schedDate == "" {
			schedDate = time.Now().Format("2006-01-02")
		}
		reason := strings.TrimSpace(asString(args["reason"]))
		if reason == "" {
			reason = "Confirmed farmer watering plan from Verdant Assistant"
		}
		var schedID int
		err := tx.QueryRow(ctx, `
			INSERT INTO irrigation_schedules (
				user_id, field_id, scheduled_date, estimated_volume_litres,
				estimated_duration_minutes, estimated_depth_mm, priority, reason,
				reason_code, model_version, status
			) VALUES (
				$1::uuid, $2, $3::date, $4, $5, $6, 'medium', $7, 'agent_confirmed', 'verdant-phase3', 'pending'
			) RETURNING id`,
			userID, fid, schedDate, vol, durMin, depth, reason,
		).Scan(&schedID)
		if err != nil {
			return nil, err
		}
		return map[string]any{
			"schedule_id":    schedID,
			"field_id":       fid,
			"scheduled_date": schedDate,
			"volume_litres":  vol,
			"depth_mm":       depth,
		}, nil

	case "save_field_observation":
		obs := asString(args["observation"])
		evKey := "obs_" + conf.ID
		var fidPtr *int
		if hasField && fid > 0 {
			fidPtr = &fid
		}
		var evID int64
		err := tx.QueryRow(ctx, `
			INSERT INTO farm_timeline_events (
				event_key, user_id, field_id, event_type, title_en, desc_en, source,
				supporting_data, relevance_score, occurred_at, recorded_at, status
			) VALUES (
				$1, $2::uuid, $3, 'farmer_observation', 'Farmer field observation', $4, 'farmer_confirmed',
				$5::jsonb, 85, NOW(), NOW(), 'active'
			) RETURNING id`,
			evKey, userID, fidPtr, obs, fmt.Sprintf(`{"confirmation_id":%q}`, conf.ID),
		).Scan(&evID)
		if err != nil {
			return nil, err
		}
		out := map[string]any{"timeline_event_id": evID, "observation": obs}
		if mPct, ok := asFloat(args["moisture_pct"]); ok {
			_, _ = tx.Exec(ctx, `
				INSERT INTO sensor_readings (field_id, moisture_percentage, recorded_at, source, validation_status, idempotency_key)
				VALUES ($1, $2, NOW(), 'manual', 'valid', $3)
				ON CONFLICT DO NOTHING`, fid, mPct, conf.IdempotencyKey)
			out["moisture_pct"] = mPct
		}
		return out, nil

	case "update_crop_stage":
		stage := asString(args["growth_stage"])
		var fieldName string
		err := tx.QueryRow(ctx, `
			UPDATE fields
			SET growth_stage = $3, updated_at = NOW()
			WHERE id = $1 AND user_id = $2::uuid
			RETURNING field_name`, fid, userID, stage).Scan(&fieldName)
		if err != nil {
			return nil, err
		}
		return map[string]any{
			"field_id":     fid,
			"field_name":   fieldName,
			"growth_stage": stage,
		}, nil

	case "generate_farm_report":
		days, _ := asInt(args["period_days"])
		if days <= 0 {
			days = 30
		}
		title := asString(args["title"])
		var totalFields int
		_ = tx.QueryRow(ctx, `SELECT COUNT(*) FROM fields WHERE user_id = $1::uuid`, userID).Scan(&totalFields)
		var irrCount int
		var totalLitres float64
		_ = tx.QueryRow(ctx, `
			SELECT COUNT(*), COALESCE(SUM(water_volume_litres), 0)
			FROM irrigation_events
			WHERE user_id = $1::uuid AND started_at >= NOW() - make_interval(days => $2)`,
			userID, days).Scan(&irrCount, &totalLitres)

		summary := fmt.Sprintf("%s: %d fields monitored, %d irrigation events totaling %.0f L over the last %d days.",
			title, totalFields, irrCount, totalLitres, days)
		suppJSON, _ := json.Marshal(map[string]any{
			"period_days":  days,
			"total_fields": totalFields,
			"events_count": irrCount,
			"total_litres": totalLitres,
		})
		var fidPtr *int
		if hasField && fid > 0 {
			fidPtr = &fid
		}
		var repID int64
		err := tx.QueryRow(ctx, `
			INSERT INTO farm_timeline_events (
				event_key, user_id, field_id, event_type, title_en, desc_en, source,
				supporting_data, relevance_score, occurred_at, recorded_at, status
			) VALUES (
				$1, $2::uuid, $3, 'farm_report', $4, $5, 'verdant_report',
				$6::jsonb, 70, NOW(), NOW(), 'active'
			) RETURNING id`,
			"rep_"+conf.ID, userID, fidPtr, title, summary, string(suppJSON),
		).Scan(&repID)
		if err != nil {
			return nil, err
		}
		return map[string]any{
			"report_event_id": repID,
			"title":           title,
			"summary":         summary,
			"total_fields":    totalFields,
			"events_count":    irrCount,
			"total_litres":    totalLitres,
		}, nil

	case "RECORD_READING":
		mPct, _ := asFloat(args["moisture"])
		var rid int
		err := tx.QueryRow(ctx, `
			INSERT INTO sensor_readings (field_id, moisture_percentage, recorded_at, source, validation_status, idempotency_key)
			VALUES ($1, $2, NOW(), 'manual', 'valid', $3)
			RETURNING id`, fid, mPct, conf.IdempotencyKey).Scan(&rid)
		if err != nil {
			return nil, err
		}
		return map[string]any{"reading_id": rid, "field_id": fid, "moisture": mPct}, nil

	case "LOG_IRRIGATION":
		vol, _ := asFloat(args["volume"])
		var eid int
		err := tx.QueryRow(ctx, `
			INSERT INTO irrigation_events (user_id, field_id, started_at, water_volume_litres, method, source, notes)
			VALUES ($1::uuid, $2, NOW(), $3, 'drip', 'manual', 'Confirmed via Verdant assistant')
			RETURNING id`, userID, fid, vol).Scan(&eid)
		if err != nil {
			return nil, err
		}
		return map[string]any{"irrigation_event_id": eid, "field_id": fid, "volume_litres": vol}, nil

	case "ACCEPT_SCHEDULE":
		sid, hasSid := asInt(args["schedule_id"])
		if !hasSid || sid <= 0 {
			err := tx.QueryRow(ctx, `
				SELECT id FROM irrigation_schedules
				WHERE user_id = $1::uuid AND field_id = $2 AND status = 'pending'
				ORDER BY scheduled_date DESC, created_at DESC LIMIT 1`, userID, fid).Scan(&sid)
			if errors.Is(err, pgx.ErrNoRows) {
				err = tx.QueryRow(ctx, `
					INSERT INTO irrigation_schedules (user_id, field_id, scheduled_date, status, reason, reason_code)
					VALUES ($1::uuid, $2, CURRENT_DATE, 'confirmed', 'Accepted via Verdant assistant', 'agent_confirmed')
					RETURNING id`, userID, fid).Scan(&sid)
				if err != nil {
					return nil, err
				}
				return map[string]any{"schedule_id": sid, "status": "confirmed"}, nil
			}
			if err != nil {
				return nil, err
			}
		}
		_, err := tx.Exec(ctx, `UPDATE irrigation_schedules SET status='confirmed', updated_at=NOW() WHERE id=$1 AND user_id=$2::uuid`, sid, userID)
		if err != nil {
			return nil, err
		}
		return map[string]any{"schedule_id": sid, "status": "confirmed"}, nil

	case "CANCEL_SCHEDULE":
		sid, _ := asInt(args["schedule_id"])
		_, err := tx.Exec(ctx, `UPDATE irrigation_schedules SET status='skipped', updated_at=NOW() WHERE id=$1 AND user_id=$2::uuid`, sid, userID)
		if err != nil {
			return nil, err
		}
		return map[string]any{"schedule_id": sid, "status": "skipped"}, nil
	}

	return nil, &ToolValidationError{Message: "unsupported confirmation tool"}
}

// ListFarmTasks lists pending/completed tasks for the signed-in farmer.
func (s *AgentToolService) ListFarmTasks(ctx context.Context, userID, statusFilter string, fieldID *int) ([]FarmTask, error) {
	if s.pool == nil {
		return nil, nil
	}
	rows, err := s.pool.Query(ctx, `
		SELECT t.id::text, t.user_id::text, t.field_id, COALESCE(f.field_name, ''),
		       t.conversation_id::text, t.source_message_id::text, t.title, t.task_type,
		       t.priority, t.due_at, t.status, t.notes, t.metadata, t.completed_at,
		       t.created_at, t.updated_at
		FROM farm_tasks t
		LEFT JOIN fields f ON f.id = t.field_id
		WHERE t.user_id = $1::uuid
		  AND ($2::text = '' OR t.status = $2::text)
		  AND ($3::int IS NULL OR t.field_id = $3::int)
		ORDER BY CASE t.status WHEN 'pending' THEN 0 ELSE 1 END, t.due_at ASC NULLS LAST, t.created_at DESC
		LIMIT 100`, userID, strings.TrimSpace(statusFilter), fieldID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []FarmTask
	for rows.Next() {
		var task FarmTask
		var metaRaw []byte
		if err := rows.Scan(
			&task.ID, &task.UserID, &task.FieldID, &task.FieldName,
			&task.ConversationID, &task.SourceMessageID, &task.Title, &task.TaskType,
			&task.Priority, &task.DueAt, &task.Status, &task.Notes, &metaRaw,
			&task.CompletedAt, &task.CreatedAt, &task.UpdatedAt,
		); err != nil {
			return nil, err
		}
		_ = json.Unmarshal(metaRaw, &task.Metadata)
		out = append(out, task)
	}
	return out, rows.Err()
}

// CreateFarmTaskDirect validates and inserts a farm task explicitly requested via /api/v1/tasks.
func (s *AgentToolService) CreateFarmTaskDirect(ctx context.Context, userID string, input map[string]any) (*FarmTask, error) {
	normArgs, _, _, err := s.ValidateAndNormalizeArgs(ctx, userID, "create_farm_task", input)
	if err != nil {
		return nil, err
	}
	var duePtr *time.Time
	if raw := strings.TrimSpace(asString(normArgs["due_at"])); raw != "" {
		if t, err := parseFlexibleTime(raw); err == nil {
			duePtr = &t
		}
	}
	var fidPtr *int
	if fid, ok := asInt(normArgs["field_id"]); ok && fid > 0 {
		fidPtr = &fid
	}
	var task FarmTask
	var metaRaw []byte
	err = s.pool.QueryRow(ctx, `
		INSERT INTO farm_tasks (user_id, field_id, title, task_type, priority, due_at, status, notes)
		VALUES ($1::uuid, $2, $3, $4, $5, $6, 'pending', $7)
		RETURNING id::text, user_id::text, field_id, conversation_id::text, source_message_id::text,
		          title, task_type, priority, due_at, status, notes, metadata, completed_at, created_at, updated_at`,
		userID, fidPtr, asString(normArgs["title"]), asString(normArgs["task_type"]),
		asString(normArgs["priority"]), duePtr, asString(normArgs["notes"]),
	).Scan(
		&task.ID, &task.UserID, &task.FieldID, &task.ConversationID, &task.SourceMessageID,
		&task.Title, &task.TaskType, &task.Priority, &task.DueAt, &task.Status,
		&task.Notes, &metaRaw, &task.CompletedAt, &task.CreatedAt, &task.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	_ = json.Unmarshal(metaRaw, &task.Metadata)
	task.FieldName = asString(normArgs["field_name"])
	return &task, nil
}

// UpdateFarmTaskStatus toggles task status ('pending'|'completed'|'cancelled'|'snoozed') scoped to userID.
func (s *AgentToolService) UpdateFarmTaskStatus(ctx context.Context, userID, taskID, status string) (*FarmTask, error) {
	st := strings.ToLower(strings.TrimSpace(status))
	switch st {
	case "pending", "completed", "cancelled", "snoozed":
	default:
		return nil, &ToolValidationError{Message: "invalid task status"}
	}
	var task FarmTask
	var metaRaw []byte
	err := s.pool.QueryRow(ctx, `
		UPDATE farm_tasks
		SET status = $3::text,
		    completed_at = CASE WHEN $3::text = 'completed' THEN NOW() ELSE NULL END,
		    updated_at = NOW()
		WHERE id = $1::uuid AND user_id = $2::uuid
		RETURNING id::text, user_id::text, field_id, conversation_id::text, source_message_id::text,
		          title, task_type, priority, due_at, status, notes, metadata, completed_at, created_at, updated_at`,
		taskID, userID, st,
	).Scan(
		&task.ID, &task.UserID, &task.FieldID, &task.ConversationID, &task.SourceMessageID,
		&task.Title, &task.TaskType, &task.Priority, &task.DueAt, &task.Status,
		&task.Notes, &metaRaw, &task.CompletedAt, &task.CreatedAt, &task.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	_ = json.Unmarshal(metaRaw, &task.Metadata)
	return &task, nil
}

// DeleteFarmTask removes a task owned by userID.
func (s *AgentToolService) DeleteFarmTask(ctx context.Context, userID, taskID string) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM farm_tasks WHERE id = $1::uuid AND user_id = $2::uuid`, taskID, userID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return pgx.ErrNoRows
	}
	return nil
}

func asString(v any) string {
	if v == nil {
		return ""
	}
	switch t := v.(type) {
	case string:
		return t
	default:
		return fmt.Sprintf("%v", t)
	}
}

func asInt(v any) (int, bool) {
	switch t := v.(type) {
	case int:
		return t, true
	case int64:
		return int(t), true
	case float64:
		return int(t), true
	case json.Number:
		n, err := t.Int64()
		return int(n), err == nil
	}
	return 0, false
}

func asFloat(v any) (float64, bool) {
	switch t := v.(type) {
	case float64:
		return t, true
	case int:
		return float64(t), true
	case int64:
		return float64(t), true
	case json.Number:
		f, err := t.Float64()
		return f, err == nil
	}
	return 0, false
}

func parseFlexibleTime(raw string) (time.Time, error) {
	if t, err := time.Parse(time.RFC3339, raw); err == nil {
		return t, nil
	}
	if d, err := time.Parse("2006-01-02", raw); err == nil {
		return d.Add(8 * time.Hour), nil
	}
	return time.Time{}, errors.New("invalid time")
}
