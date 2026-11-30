package services

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var ErrConversationNotFound = errors.New("conversation not found")
var ErrMemoryFactNotFound = errors.New("memory fact not found")

var AllowedMemoryProvenance = map[string]bool{
	"user_entered":    true,
	"sensor_verified": true,
	"soil_lab":        true,
	"confirmed_ai":    true,
}

type ConversationRecord struct {
	ID             string    `json:"id"`
	UserID         string    `json:"user_id"`
	PrimaryFieldID *int      `json:"primary_field_id,omitempty"`
	Title          string    `json:"title"`
	Language       string    `json:"language"`
	Pinned         bool      `json:"pinned"`
	Archived       bool      `json:"archived"`
	MessageCount   int       `json:"message_count"`
	LastPreview    string    `json:"last_preview,omitempty"`
	LastMessageAt  time.Time `json:"last_message_at"`
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`
}

type MessageRecord struct {
	ID                    string          `json:"id"`
	ConversationID        string          `json:"conversation_id"`
	UserID                string          `json:"user_id"`
	ClientIdempotencyKey  *string         `json:"client_idempotency_key,omitempty"`
	ParentMessageID       *string         `json:"parent_message_id,omitempty"`
	Role                  string          `json:"role"`
	Content               string          `json:"content"`
	StructuredPayload     json.RawMessage `json:"structured_payload,omitempty"`
	Intent                string          `json:"intent,omitempty"`
	ProviderUsed          string          `json:"provider_used,omitempty"`
	ModelName             string          `json:"model_name,omitempty"`
	Citations             json.RawMessage `json:"citations,omitempty"`
	ToolTraces            json.RawMessage `json:"tool_traces,omitempty"`
	IsRegenerated         bool            `json:"is_regenerated"`
	Active                bool            `json:"active"`
	CreatedAt             time.Time       `json:"created_at"`
}

type ConversationContextRecord struct {
	ConversationID      string          `json:"conversation_id"`
	ActiveFieldIDs      []int32         `json:"active_field_ids"`
	ActiveIntent        string          `json:"active_intent"`
	LastFieldID         *int            `json:"last_field_id,omitempty"`
	LastFieldName       string          `json:"last_field_name,omitempty"`
	PendingConfirmation string          `json:"pending_confirmation,omitempty"`
	StateJSON           json.RawMessage `json:"state_json,omitempty"`
	UpdatedAt           time.Time       `json:"updated_at"`
}

type ConversationSummaryRecord struct {
	ID             string    `json:"id"`
	ConversationID string    `json:"conversation_id"`
	SummaryText    string    `json:"summary_text"`
	MessageCount   int       `json:"message_count"`
	CreatedAt      time.Time `json:"created_at"`
}

type ConversationDetail struct {
	Conversation ConversationRecord         `json:"conversation"`
	Context      *ConversationContextRecord `json:"context,omitempty"`
	Summary      *ConversationSummaryRecord `json:"summary,omitempty"`
	Messages     []MessageRecord            `json:"messages"`
	TotalCount   int                        `json:"total_messages"`
}

type FarmerMemoryFact struct {
	ID           string          `json:"id"`
	UserID       string          `json:"user_id"`
	FieldID      *int            `json:"field_id,omitempty"`
	FactKey      string          `json:"fact_key"`
	FactLabel    string          `json:"fact_label"`
	FactValue    json.RawMessage `json:"fact_value"`
	Provenance   string          `json:"provenance"`
	Confidence   float64         `json:"confidence"`
	VerifiedAt   time.Time       `json:"verified_at"`
	SupersededBy *string         `json:"superseded_by,omitempty"`
	Active       bool            `json:"active"`
	CreatedAt    time.Time       `json:"created_at"`
	UpdatedAt    time.Time       `json:"updated_at"`
}

type ConversationService struct {
	Pool *pgxpool.Pool
}

func NewConversationService(pool *pgxpool.Pool) *ConversationService {
	return &ConversationService{Pool: pool}
}

func normalizeConvTitle(title string) string {
	t := strings.TrimSpace(title)
	if t == "" {
		return "Farm conversation"
	}
	if utf8.RuneCountInString(t) > 90 {
		r := []rune(t)
		return strings.TrimSpace(string(r[:87])) + "..."
	}
	return t
}

// CreateConversation opens a persistent multi-turn thread owned by userID.
func (s *ConversationService) CreateConversation(ctx context.Context, userID string, primaryFieldID *int, title, language string) (*ConversationRecord, error) {
	if s == nil || s.Pool == nil {
		return nil, errors.New("database pool unavailable")
	}
	if language != "hi" && language != "kn" && language != "ta" {
		language = "en"
	}
	id := uuid.NewString()
	cleanTitle := normalizeConvTitle(title)
	row := s.Pool.QueryRow(ctx, `
		INSERT INTO conversations (id, user_id, primary_field_id, title, language)
		VALUES ($1::uuid, $2::uuid, $3, $4, $5)
		RETURNING id::text, user_id::text, primary_field_id, title, language, pinned, archived,
		          0 AS msg_cnt, '' AS last_preview, last_message_at, created_at, updated_at
	`, id, userID, primaryFieldID, cleanTitle, language)
	var rec ConversationRecord
	if err := row.Scan(&rec.ID, &rec.UserID, &rec.PrimaryFieldID, &rec.Title, &rec.Language,
		&rec.Pinned, &rec.Archived, &rec.MessageCount, &rec.LastPreview,
		&rec.LastMessageAt, &rec.CreatedAt, &rec.UpdatedAt); err != nil {
		return nil, err
	}
	_, _ = s.Pool.Exec(ctx, `
		INSERT INTO conversation_context (conversation_id, user_id)
		VALUES ($1::uuid, $2::uuid) ON CONFLICT DO NOTHING
	`, id, userID)
	_, _ = s.Pool.Exec(ctx, `
		INSERT INTO conversation_events (conversation_id, user_id, event_type, payload)
		VALUES ($1::uuid, $2::uuid, 'created', $3::jsonb)
	`, id, userID, fmt.Sprintf(`{"title":%q}`, cleanTitle))
	return &rec, nil
}

// EnsureConversation loads an existing conversation owned by userID or creates one cleanly.
func (s *ConversationService) EnsureConversation(ctx context.Context, userID, requestedID, titleHint, language string, fieldID *int) (*ConversationRecord, error) {
	if _, err := uuid.Parse(requestedID); err == nil {
		var rec ConversationRecord
		row := s.Pool.QueryRow(ctx, `
			SELECT c.id::text, c.user_id::text, c.primary_field_id, c.title, c.language,
			       c.pinned, c.archived,
			       COALESCE((SELECT COUNT(*) FROM messages m WHERE m.conversation_id = c.id AND m.active = TRUE), 0),
			       COALESCE((SELECT LEFT(m.content, 120) FROM messages m WHERE m.conversation_id = c.id AND m.active = TRUE ORDER BY m.created_at DESC LIMIT 1), ''),
			       c.last_message_at, c.created_at, c.updated_at
			FROM conversations c
			WHERE c.id = $1::uuid AND c.user_id = $2::uuid
		`, requestedID, userID)
		err := row.Scan(&rec.ID, &rec.UserID, &rec.PrimaryFieldID, &rec.Title, &rec.Language,
			&rec.Pinned, &rec.Archived, &rec.MessageCount, &rec.LastPreview,
			&rec.LastMessageAt, &rec.CreatedAt, &rec.UpdatedAt)
		if err == nil {
			return &rec, nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return nil, err
		}
		// Unauthorized/foreign UUID check: verify if UUID exists under another farmer
		var ownerID string
		if checkErr := s.Pool.QueryRow(ctx, `SELECT user_id::text FROM conversations WHERE id = $1::uuid`, requestedID).Scan(&ownerID); checkErr == nil && ownerID != userID {
			return nil, ErrConversationNotFound
		}
	}
	return s.CreateConversation(ctx, userID, fieldID, titleHint, language)
}

func (s *ConversationService) ListConversations(ctx context.Context, userID, search string, includeArchived bool, limit, offset int) ([]ConversationRecord, error) {
	if limit <= 0 || limit > 100 {
		limit = 30
	}
	if offset < 0 {
		offset = 0
	}
	q := strings.TrimSpace(search)
	rows, err := s.Pool.Query(ctx, `
		SELECT c.id::text, c.user_id::text, c.primary_field_id, c.title, c.language,
		       c.pinned, c.archived,
		       COALESCE((SELECT COUNT(*) FROM messages m WHERE m.conversation_id = c.id AND m.active = TRUE), 0) AS msg_cnt,
		       COALESCE((SELECT LEFT(m.content, 120) FROM messages m WHERE m.conversation_id = c.id AND m.active = TRUE ORDER BY m.created_at DESC LIMIT 1), '') AS last_preview,
		       c.last_message_at, c.created_at, c.updated_at
		FROM conversations c
		WHERE c.user_id = $1::uuid
		  AND ($2::boolean = TRUE OR c.archived = FALSE)
		  AND (
		      $3::text = ''
		      OR c.title ILIKE '%' || $3 || '%'
		      OR EXISTS (
		          SELECT 1 FROM messages m
		          WHERE m.conversation_id = c.id AND m.active = TRUE
		            AND (to_tsvector('english', m.content) @@ plainto_tsquery('english', $3) OR m.content ILIKE '%' || $3 || '%')
		      )
		  )
		ORDER BY c.pinned DESC, c.last_message_at DESC
		LIMIT $4 OFFSET $5
	`, userID, includeArchived, q, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []ConversationRecord{}
	for rows.Next() {
		var r ConversationRecord
		if scanErr := rows.Scan(&r.ID, &r.UserID, &r.PrimaryFieldID, &r.Title, &r.Language,
			&r.Pinned, &r.Archived, &r.MessageCount, &r.LastPreview,
			&r.LastMessageAt, &r.CreatedAt, &r.UpdatedAt); scanErr != nil {
			return nil, scanErr
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *ConversationService) GetConversation(ctx context.Context, userID, convID string, limit, offset int) (*ConversationDetail, error) {
	if _, err := uuid.Parse(convID); err != nil {
		return nil, ErrConversationNotFound
	}
	if limit <= 0 || limit > 200 {
		limit = 100
	}
	if offset < 0 {
		offset = 0
	}

	var conv ConversationRecord
	err := s.Pool.QueryRow(ctx, `
		SELECT c.id::text, c.user_id::text, c.primary_field_id, c.title, c.language,
		       c.pinned, c.archived,
		       COALESCE((SELECT COUNT(*) FROM messages m WHERE m.conversation_id = c.id AND m.active = TRUE), 0),
		       COALESCE((SELECT LEFT(m.content, 120) FROM messages m WHERE m.conversation_id = c.id AND m.active = TRUE ORDER BY m.created_at DESC LIMIT 1), ''),
		       c.last_message_at, c.created_at, c.updated_at
		FROM conversations c
		WHERE c.id = $1::uuid AND c.user_id = $2::uuid
	`, convID, userID).Scan(
		&conv.ID, &conv.UserID, &conv.PrimaryFieldID, &conv.Title, &conv.Language,
		&conv.Pinned, &conv.Archived, &conv.MessageCount, &conv.LastPreview,
		&conv.LastMessageAt, &conv.CreatedAt, &conv.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrConversationNotFound
	}
	if err != nil {
		return nil, err
	}

	var cctx ConversationContextRecord
	var ctxPtr *ConversationContextRecord
	if err := s.Pool.QueryRow(ctx, `
		SELECT conversation_id::text, active_field_ids, active_intent, last_field_id,
		       last_field_name, pending_confirmation, state_json, updated_at
		FROM conversation_context WHERE conversation_id = $1::uuid AND user_id = $2::uuid
	`, convID, userID).Scan(&cctx.ConversationID, &cctx.ActiveFieldIDs, &cctx.ActiveIntent,
		&cctx.LastFieldID, &cctx.LastFieldName, &cctx.PendingConfirmation, &cctx.StateJSON, &cctx.UpdatedAt); err == nil {
		ctxPtr = &cctx
	}

	var sum ConversationSummaryRecord
	var sumPtr *ConversationSummaryRecord
	if err := s.Pool.QueryRow(ctx, `
		SELECT id::text, conversation_id::text, summary_text, message_count, created_at
		FROM conversation_summaries
		WHERE conversation_id = $1::uuid
		ORDER BY created_at DESC LIMIT 1
	`, convID).Scan(&sum.ID, &sum.ConversationID, &sum.SummaryText, &sum.MessageCount, &sum.CreatedAt); err == nil {
		sumPtr = &sum
	}

	rows, err := s.Pool.Query(ctx, `
		SELECT id::text, conversation_id::text, user_id::text, client_idempotency_key,
		       parent_message_id::text, role, content, structured_payload, intent,
		       provider_used, model_name, citations, tool_traces, is_regenerated, active, created_at
		FROM messages
		WHERE conversation_id = $1::uuid AND user_id = $2::uuid AND active = TRUE
		ORDER BY created_at ASC
		LIMIT $3 OFFSET $4
	`, convID, userID, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	msgs := []MessageRecord{}
	for rows.Next() {
		var m MessageRecord
		if scanErr := rows.Scan(
			&m.ID, &m.ConversationID, &m.UserID, &m.ClientIdempotencyKey, &m.ParentMessageID,
			&m.Role, &m.Content, &m.StructuredPayload, &m.Intent, &m.ProviderUsed, &m.ModelName,
			&m.Citations, &m.ToolTraces, &m.IsRegenerated, &m.Active, &m.CreatedAt,
		); scanErr != nil {
			return nil, scanErr
		}
		msgs = append(msgs, m)
	}

	return &ConversationDetail{
		Conversation: conv,
		Context:      ctxPtr,
		Summary:      sumPtr,
		Messages:     msgs,
		TotalCount:   conv.MessageCount,
	}, nil
}

func (s *ConversationService) UpdateConversation(ctx context.Context, userID, convID string, title *string, pinned, archived *bool, primaryFieldID *int) (*ConversationRecord, error) {
	if _, err := uuid.Parse(convID); err != nil {
		return nil, ErrConversationNotFound
	}
	detail, err := s.GetConversation(ctx, userID, convID, 1, 0)
	if err != nil {
		return nil, err
	}
	c := detail.Conversation
	if title != nil {
		c.Title = normalizeConvTitle(*title)
	}
	if pinned != nil {
		c.Pinned = *pinned
	}
	if archived != nil {
		c.Archived = *archived
	}
	if primaryFieldID != nil {
		c.PrimaryFieldID = primaryFieldID
	}
	_, err = s.Pool.Exec(ctx, `
		UPDATE conversations
		SET title = $1, pinned = $2, archived = $3, primary_field_id = $4, updated_at = NOW()
		WHERE id = $5::uuid AND user_id = $6::uuid
	`, c.Title, c.Pinned, c.Archived, c.PrimaryFieldID, convID, userID)
	if err != nil {
		return nil, err
	}
	return &c, nil
}

func (s *ConversationService) DeleteConversation(ctx context.Context, userID, convID string) error {
	if _, err := uuid.Parse(convID); err != nil {
		return ErrConversationNotFound
	}
	tag, err := s.Pool.Exec(ctx, `DELETE FROM conversations WHERE id = $1::uuid AND user_id = $2::uuid`, convID, userID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrConversationNotFound
	}
	return nil
}

type TurnPersistInput struct {
	ConversationID       string
	UserID               string
	UserText             string
	ClientIdempotencyKey string
	AssistantText        string
	StructuredPayload    any
	Citations            any
	ToolTraces           any
	Intent               string
	ProviderUsed         string
	ModelName            string
	LastFieldID          *int
	LastFieldName        string
	ActiveFieldIDs       []int32
	PendingConfirm       string
	IsRegenerated        bool
	ParentMessageID      *string
	SupersedeMessageID   *string
}

// AppendTurn persists the user prompt, assistant reply, structured cards, citations, and rolling context.
func (s *ConversationService) AppendTurn(ctx context.Context, in TurnPersistInput) (userMsgID string, assistantMsgID string, err error) {
	if s == nil || s.Pool == nil {
		return "", "", nil
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return "", "", err
	}
	defer tx.Rollback(ctx)

	// Deduplicate idempotent retries if client sent client_idempotency_key
	if in.ClientIdempotencyKey != "" && !in.IsRegenerated {
		var existingUserID string
		if lookErr := tx.QueryRow(ctx, `
			SELECT id::text FROM messages
			WHERE conversation_id = $1::uuid AND client_idempotency_key = $2 AND active = TRUE
			LIMIT 1
		`, in.ConversationID, in.ClientIdempotencyKey).Scan(&existingUserID); lookErr == nil {
			var existingAssistantID string
			_ = tx.QueryRow(ctx, `
				SELECT id::text FROM messages
				WHERE conversation_id = $1::uuid AND parent_message_id = $2::uuid AND role = 'assistant' AND active = TRUE
				LIMIT 1
			`, in.ConversationID, existingUserID).Scan(&existingAssistantID)
			return existingUserID, existingAssistantID, tx.Commit(ctx)
		}
	}

	if in.SupersedeMessageID != nil && *in.SupersedeMessageID != "" {
		_, _ = tx.Exec(ctx, `
			UPDATE messages SET active = FALSE
			WHERE id = $1::uuid AND conversation_id = $2::uuid AND user_id = $3::uuid
		`, *in.SupersedeMessageID, in.ConversationID, in.UserID)
	}

	now := time.Now().UTC()
	if !in.IsRegenerated {
		userMsgID = uuid.NewString()
		var keyPtr *string
		if in.ClientIdempotencyKey != "" {
			keyPtr = &in.ClientIdempotencyKey
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO messages (id, conversation_id, user_id, client_idempotency_key, role, content, intent, active, created_at)
			VALUES ($1::uuid, $2::uuid, $3::uuid, $4, 'user', $5, $6, TRUE, $7)
		`, userMsgID, in.ConversationID, in.UserID, keyPtr, in.UserText, in.Intent, now); err != nil {
			return "", "", err
		}
	} else if in.ParentMessageID != nil {
		userMsgID = *in.ParentMessageID
	}

	assistantMsgID = uuid.NewString()
	payloadJSON, _ := json.Marshal(in.StructuredPayload)
	if len(payloadJSON) == 0 {
		payloadJSON = []byte("{}")
	}
	citJSON, _ := json.Marshal(in.Citations)
	if len(citJSON) == 0 || string(citJSON) == "null" {
		citJSON = []byte("[]")
	}
	traceJSON, _ := json.Marshal(in.ToolTraces)
	if len(traceJSON) == 0 || string(traceJSON) == "null" {
		traceJSON = []byte("[]")
	}

	var parentUUID *string
	if userMsgID != "" {
		parentUUID = &userMsgID
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO messages (
			id, conversation_id, user_id, parent_message_id, role, content,
			structured_payload, intent, provider_used, model_name, citations, tool_traces,
			is_regenerated, active, created_at
		)
		VALUES ($1::uuid, $2::uuid, $3::uuid, $4::uuid, 'assistant', $5, $6::jsonb, $7, $8, $9, $10::jsonb, $11::jsonb, $12, TRUE, $13)
	`, assistantMsgID, in.ConversationID, in.UserID, parentUUID, in.AssistantText,
		string(payloadJSON), in.Intent, in.ProviderUsed, in.ModelName, string(citJSON), string(traceJSON),
		in.IsRegenerated, now.Add(time.Millisecond)); err != nil {
		return "", "", err
	}

	// Auto-title conversation on first user prompt when still default
	cleanHint := normalizeConvTitle(in.UserText)
	if _, err := tx.Exec(ctx, `
		UPDATE conversations
		SET last_message_at = $1,
		    updated_at = $1,
		    primary_field_id = COALESCE(primary_field_id, $2),
		    title = CASE WHEN title IN ('Farm conversation', 'New chat', 'New farm conversation') THEN $3 ELSE title END
		WHERE id = $4::uuid AND user_id = $5::uuid
	`, now, in.LastFieldID, cleanHint, in.ConversationID, in.UserID); err != nil {
		return "", "", err
	}

	if in.ActiveFieldIDs == nil {
		in.ActiveFieldIDs = []int32{}
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO conversation_context (
			conversation_id, user_id, active_field_ids, active_intent, last_field_id, last_field_name, pending_confirmation, updated_at
		)
		VALUES ($1::uuid, $2::uuid, $3, $4, $5, $6, $7, $8)
		ON CONFLICT (conversation_id) DO UPDATE SET
			active_field_ids = CASE WHEN cardinality(EXCLUDED.active_field_ids) > 0 THEN EXCLUDED.active_field_ids ELSE conversation_context.active_field_ids END,
			active_intent = EXCLUDED.active_intent,
			last_field_id = COALESCE(EXCLUDED.last_field_id, conversation_context.last_field_id),
			last_field_name = CASE WHEN EXCLUDED.last_field_name <> '' THEN EXCLUDED.last_field_name ELSE conversation_context.last_field_name END,
			pending_confirmation = EXCLUDED.pending_confirmation,
			updated_at = EXCLUDED.updated_at
	`, in.ConversationID, in.UserID, in.ActiveFieldIDs, in.Intent, in.LastFieldID, in.LastFieldName, in.PendingConfirm, now); err != nil {
		return "", "", err
	}

	evtType := "turn_saved"
	if in.IsRegenerated {
		evtType = "message_regenerated"
	}
	_, _ = tx.Exec(ctx, `
		INSERT INTO conversation_events (conversation_id, user_id, event_type, payload, created_at)
		VALUES ($1::uuid, $2::uuid, $3, $4::jsonb, $5)
	`, in.ConversationID, in.UserID, evtType, fmt.Sprintf(`{"intent":%q,"provider":%q}`, in.Intent, in.ProviderUsed), now)

	if err := tx.Commit(ctx); err != nil {
		return "", "", err
	}
	return userMsgID, assistantMsgID, nil
}

// RefreshSummaryIfNeeded builds a compact conversation summary once active turns grow >= 6 messages.
func (s *ConversationService) RefreshSummaryIfNeeded(ctx context.Context, userID, convID string) {
	if s == nil || s.Pool == nil {
		return
	}
	var activeCount int
	if err := s.Pool.QueryRow(ctx, `SELECT COUNT(*) FROM messages WHERE conversation_id = $1::uuid AND user_id = $2::uuid AND active = TRUE`, convID, userID).Scan(&activeCount); err != nil || activeCount < 6 {
		return
	}
	var prevMsgCount int
	_ = s.Pool.QueryRow(ctx, `SELECT COALESCE(MAX(message_count), 0) FROM conversation_summaries WHERE conversation_id = $1::uuid`, convID).Scan(&prevMsgCount)
	if activeCount-prevMsgCount < 4 {
		return
	}

	rows, err := s.Pool.Query(ctx, `
		SELECT id::text, role, content, intent
		FROM messages
		WHERE conversation_id = $1::uuid AND user_id = $2::uuid AND active = TRUE
		ORDER BY created_at ASC
		LIMIT 20
	`, convID, userID)
	if err != nil {
		return
	}
	defer rows.Close()

	var lines []string
	var lastMsgID string
	for rows.Next() {
		var id, role, content, intent string
		if scanErr := rows.Scan(&id, &role, &content, &intent); scanErr == nil {
			lastMsgID = id
			snippet := strings.ReplaceAll(strings.TrimSpace(content), "\n", " ")
			if utf8.RuneCountInString(snippet) > 140 {
				r := []rune(snippet)
				snippet = string(r[:137]) + "..."
			}
			prefix := "Farmer"
			if role == "assistant" {
				prefix = "Verdant"
			}
			lines = append(lines, fmt.Sprintf("- %s (%s): %s", prefix, intent, snippet))
		}
	}
	if len(lines) == 0 {
		return
	}
	summaryText := "Earlier conversation highlights:\n" + strings.Join(lines, "\n")
	tokenEst := len(strings.Fields(summaryText))
	_, _ = s.Pool.Exec(ctx, `
		INSERT INTO conversation_summaries (conversation_id, up_to_message_id, summary_text, token_count, message_count)
		VALUES ($1::uuid, NULLIF($2,'')::uuid, $3, $4, $5)
	`, convID, lastMsgID, summaryText, tokenEst, activeCount)
}

func (s *ConversationService) ExportConversation(ctx context.Context, userID, convID, format string) (string, string, error) {
	detail, err := s.GetConversation(ctx, userID, convID, 200, 0)
	if err != nil {
		return "", "", err
	}
	if strings.EqualFold(format, "json") {
		b, err := json.MarshalIndent(detail, "", "  ")
		return string(b), "application/json", err
	}
	var b strings.Builder
	b.WriteString(fmt.Sprintf("# %s\n\n", detail.Conversation.Title))
	b.WriteString(fmt.Sprintf("- **Language:** %s\n- **Started:** %s\n- **Messages:** %d\n\n",
		detail.Conversation.Language, detail.Conversation.CreatedAt.Format(time.RFC3339), len(detail.Messages)))
	if detail.Summary != nil {
		b.WriteString("## Conversation Summary\n" + detail.Summary.SummaryText + "\n\n")
	}
	b.WriteString("## Messages\n\n")
	for _, m := range detail.Messages {
		who := "Farmer"
		if m.Role == "assistant" {
			who = "Verdant"
		}
		b.WriteString(fmt.Sprintf("### %s (%s)\n%s\n\n", who, m.CreatedAt.UTC().Format("2006-01-02 15:04 UTC"), m.Content))
	}
	return b.String(), "text/markdown; charset=utf-8", nil
}

// --- Persistent Verified Farmer Memory ---

func (s *ConversationService) ListMemoryFacts(ctx context.Context, userID string, fieldID *int) ([]FarmerMemoryFact, error) {
	if s == nil || s.Pool == nil {
		return []FarmerMemoryFact{}, nil
	}
	rows, err := s.Pool.Query(ctx, `
		SELECT id::text, user_id::text, field_id, fact_key, fact_label, fact_value,
		       provenance, confidence, verified_at, superseded_by::text, active, created_at, updated_at
		FROM farmer_memory_facts
		WHERE user_id = $1::uuid AND active = TRUE
		  AND ($2::int IS NULL OR field_id IS NULL OR field_id = $2::int)
		ORDER BY updated_at DESC
	`, userID, fieldID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []FarmerMemoryFact{}
	for rows.Next() {
		var f FarmerMemoryFact
		if scanErr := rows.Scan(&f.ID, &f.UserID, &f.FieldID, &f.FactKey, &f.FactLabel, &f.FactValue,
			&f.Provenance, &f.Confidence, &f.VerifiedAt, &f.SupersededBy, &f.Active, &f.CreatedAt, &f.UpdatedAt); scanErr != nil {
			return nil, scanErr
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

func (s *ConversationService) UpsertMemoryFact(ctx context.Context, userID string, fieldID *int, key, label string, value any, provenance string, confidence float64) (*FarmerMemoryFact, error) {
	if !AllowedMemoryProvenance[provenance] {
		return nil, fmt.Errorf("rejected memory provenance %q: unverified AI assumptions cannot be saved as permanent farm facts", provenance)
	}
	cleanKey := strings.TrimSpace(key)
	if cleanKey == "" {
		return nil, errors.New("fact_key is required")
	}
	valBytes, err := json.Marshal(value)
	if err != nil {
		return nil, err
	}
	if confidence <= 0 || confidence > 1.0 {
		confidence = 1.0
	}

	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	newID := uuid.NewString()
	var oldID string
	_ = tx.QueryRow(ctx, `
		SELECT id::text FROM farmer_memory_facts
		WHERE user_id = $1::uuid AND fact_key = $2 AND active = TRUE
		  AND ((field_id IS NULL AND $3::int IS NULL) OR field_id = $3::int)
		ORDER BY updated_at DESC LIMIT 1
	`, userID, cleanKey, fieldID).Scan(&oldID)

	var created FarmerMemoryFact
	if err := tx.QueryRow(ctx, `
		INSERT INTO farmer_memory_facts (id, user_id, field_id, fact_key, fact_label, fact_value, provenance, confidence, verified_at, active)
		VALUES ($1::uuid, $2::uuid, $3, $4, $5, $6::jsonb, $7, $8, NOW(), TRUE)
		RETURNING id::text, user_id::text, field_id, fact_key, fact_label, fact_value,
		          provenance, confidence, verified_at, superseded_by::text, active, created_at, updated_at
	`, newID, userID, fieldID, cleanKey, strings.TrimSpace(label), string(valBytes), provenance, confidence).Scan(
		&created.ID, &created.UserID, &created.FieldID, &created.FactKey, &created.FactLabel, &created.FactValue,
		&created.Provenance, &created.Confidence, &created.VerifiedAt, &created.SupersededBy, &created.Active, &created.CreatedAt, &created.UpdatedAt,
	); err != nil {
		return nil, err
	}

	if oldID != "" {
		_, _ = tx.Exec(ctx, `
			UPDATE farmer_memory_facts SET active = FALSE, superseded_by = $1::uuid, updated_at = NOW()
			WHERE id = $2::uuid AND user_id = $3::uuid
		`, newID, oldID, userID)
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return &created, nil
}

func (s *ConversationService) CorrectMemoryFact(ctx context.Context, userID, factID string, newValue any, newLabel *string) (*FarmerMemoryFact, error) {
	if _, err := uuid.Parse(factID); err != nil {
		return nil, ErrMemoryFactNotFound
	}
	var existing FarmerMemoryFact
	err := s.Pool.QueryRow(ctx, `
		SELECT id::text, field_id, fact_key, fact_label
		FROM farmer_memory_facts
		WHERE id = $1::uuid AND user_id = $2::uuid AND active = TRUE
	`, factID, userID).Scan(&existing.ID, &existing.FieldID, &existing.FactKey, &existing.FactLabel)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrMemoryFactNotFound
	}
	if err != nil {
		return nil, err
	}
	lbl := existing.FactLabel
	if newLabel != nil && strings.TrimSpace(*newLabel) != "" {
		lbl = strings.TrimSpace(*newLabel)
	}
	return s.UpsertMemoryFact(ctx, userID, existing.FieldID, existing.FactKey, lbl, newValue, "user_entered", 1.0)
}

func (s *ConversationService) DeleteMemoryFact(ctx context.Context, userID, factID string) error {
	if _, err := uuid.Parse(factID); err != nil {
		return ErrMemoryFactNotFound
	}
	tag, err := s.Pool.Exec(ctx, `
		UPDATE farmer_memory_facts SET active = FALSE, updated_at = NOW()
		WHERE id = $1::uuid AND user_id = $2::uuid AND active = TRUE
	`, factID, userID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrMemoryFactNotFound
	}
	return nil
}
