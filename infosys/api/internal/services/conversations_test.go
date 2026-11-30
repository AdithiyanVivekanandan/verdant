package services

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/joho/godotenv"

	"verdant/api/internal/database"
)

func TestFarmerMemoryRejectsUnverifiedAIAssumptions(t *testing.T) {
	svc := NewConversationService(nil)
	for _, bad := range []string{"unverified_assumption", "model_guess", "hallucinated", ""} {
		_, err := svc.UpsertMemoryFact(context.Background(), uuid.NewString(), nil, "water_source", "Water", "borewell", bad, 0.5)
		if err == nil {
			t.Fatalf("expected provenance %q to be rejected", bad)
		}
	}
}

func TestConversationLifecyclePersistenceAndMemoryCorrection(t *testing.T) {
	_ = godotenv.Load("../../.env")
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		t.Skip("DATABASE_URL not set; skipping live Postgres conversation test")
	}
	ctx := context.Background()
	pool, err := database.NewPool(ctx, dsn)
	if err != nil {
		t.Skipf("pool error: %v", err)
	}
	defer pool.Close()

	var ownerID string
	if err := pool.QueryRow(ctx, "SELECT id::text FROM profiles LIMIT 1").Scan(&ownerID); err != nil {
		t.Skipf("no profile available for integration test: %v", err)
	}

	svc := NewConversationService(pool)

	// 1. Create conversation
	conv, err := svc.CreateConversation(ctx, ownerID, nil, "New farm conversation", "en")
	if err != nil {
		t.Fatalf("CreateConversation failed: %v", err)
	}
	defer func() { _ = svc.DeleteConversation(ctx, ownerID, conv.ID) }()

	// 2. Append turn with idempotency key and confirm auto-titling + deduplication
	u1, a1, err := svc.AppendTurn(ctx, TurnPersistInput{
		ConversationID:       conv.ID,
		UserID:               ownerID,
		UserText:             "Should I irrigate North east field tomorrow?",
		ClientIdempotencyKey: "k-test-1",
		AssistantText:        "Check soil moisture first before irrigating.",
		Intent:               "irrigation_need",
		ProviderUsed:         "deterministic_agronomic_engine",
	})
	if err != nil || u1 == "" || a1 == "" {
		t.Fatalf("AppendTurn failed: u=%q a=%q err=%v", u1, a1, err)
	}
	u1Dup, a1Dup, err := svc.AppendTurn(ctx, TurnPersistInput{
		ConversationID:       conv.ID,
		UserID:               ownerID,
		UserText:             "Should I irrigate North east field tomorrow?",
		ClientIdempotencyKey: "k-test-1",
		AssistantText:        "Duplicate should not create new row.",
	})
	if err != nil || u1Dup != u1 || a1Dup != a1 {
		t.Fatalf("idempotency deduplication failed: got (%q,%q) want (%q,%q) err=%v", u1Dup, a1Dup, u1, a1, err)
	}

	// 3. Cross-tenant isolation check: foreign user cannot load or append to this conversation
	foreignUser := uuid.NewString()
	if _, err := svc.GetConversation(ctx, foreignUser, conv.ID, 50, 0); err != ErrConversationNotFound {
		t.Fatalf("expected ErrConversationNotFound for unauthorized user, got %v", err)
	}
	if _, err := svc.EnsureConversation(ctx, foreignUser, conv.ID, "hijack", "en", nil); err != ErrConversationNotFound {
		t.Fatalf("expected EnsureConversation cross-tenant block, got %v", err)
	}

	// 4. Add more turns to trigger rolling summary (>= 6 active messages)
	for i := 0; i < 3; i++ {
		_, _, err = svc.AppendTurn(ctx, TurnPersistInput{
			ConversationID: conv.ID,
			UserID:         ownerID,
			UserText:       "Follow-up rain check turn",
			AssistantText:  "Light rain expected over the next 48 hours.",
			Intent:         "weather_irrigation",
		})
		if err != nil {
			t.Fatalf("follow-up AppendTurn %d failed: %v", i, err)
		}
	}
	svc.RefreshSummaryIfNeeded(ctx, ownerID, conv.ID)

	// 5. Regenerate latest turn cleanly and inspect detail + Markdown export
	_, regenID, err := svc.AppendTurn(ctx, TurnPersistInput{
		ConversationID:     conv.ID,
		UserID:             ownerID,
		UserText:           "Follow-up rain check turn",
		AssistantText:      "Updated regenerated weather guidance.",
		Intent:             "weather_irrigation",
		IsRegenerated:      true,
		ParentMessageID:    &u1,
		SupersedeMessageID: &a1,
	})
	if err != nil || regenID == "" {
		t.Fatalf("regeneration failed: %v", err)
	}

	detail, err := svc.GetConversation(ctx, ownerID, conv.ID, 100, 0)
	if err != nil {
		t.Fatalf("GetConversation failed: %v", err)
	}
	if detail.Conversation.Title == "New farm conversation" {
		t.Fatalf("expected auto-titled conversation, still default")
	}
	if detail.Summary == nil || !strings.Contains(detail.Summary.SummaryText, "Earlier conversation") {
		t.Fatalf("expected rolling conversation summary to be generated")
	}
	md, mime, err := svc.ExportConversation(ctx, ownerID, conv.ID, "md")
	if err != nil || !strings.Contains(mime, "markdown") || !strings.Contains(md, "Updated regenerated weather guidance") {
		t.Fatalf("unexpected export: mime=%q err=%v", mime, err)
	}

	// 6. Search conversations & memory upsert + correction chain
	found, err := svc.ListConversations(ctx, ownerID, "North east field", false, 10, 0)
	if err != nil || len(found) == 0 {
		t.Fatalf("expected ListConversations search hit, got %+v err=%v", found, err)
	}

	fact, err := svc.UpsertMemoryFact(ctx, ownerID, nil, "test_water_src_"+uuid.NewString()[:6], "Irrigation Water Source", "Open borewell (5 HP)", "user_entered", 1.0)
	if err != nil {
		t.Fatalf("UpsertMemoryFact failed: %v", err)
	}
	defer func() { _ = svc.DeleteMemoryFact(ctx, ownerID, fact.ID) }()

	corrected, err := svc.CorrectMemoryFact(ctx, ownerID, fact.ID, "Drip + farm pond reserve", nil)
	if err != nil || corrected.ID == fact.ID {
		t.Fatalf("CorrectMemoryFact failed: %+v err=%v", corrected, err)
	}
	defer func() { _ = svc.DeleteMemoryFact(ctx, ownerID, corrected.ID) }()
}
