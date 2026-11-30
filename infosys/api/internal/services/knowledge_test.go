package services

import (
	"context"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/joho/godotenv"

	"verdant/api/internal/database"
)

func TestEmbedText384MatchesPythonParityAndNormalization(t *testing.T) {
	vec := EmbedText384("rice water depth")
	if len(vec) != KnowledgeEmbedDim {
		t.Fatalf("expected %d dims, got %d", KnowledgeEmbedDim, len(vec))
	}
	// Exact prefix checked against Python services/agri-knowledge/embedder.py output:
	// [0.0, 0.132164, 0.0, 0.0, 0.132164, 0.0]
	expectedPrefix := []float64{0.0, 0.132164, 0.0, 0.0, 0.132164, 0.0}
	for i, want := range expectedPrefix {
		if math.Abs(vec[i]-want) > 1e-6 {
			t.Fatalf("parity mismatch at dim %d: got %v, want %v", i, vec[i], want)
		}
	}

	var normSq float64
	for _, x := range vec {
		normSq += x * x
	}
	if math.Abs(math.Sqrt(normSq)-1.0) > 1e-4 {
		t.Fatalf("expected L2 norm 1.0, got %v", math.Sqrt(normSq))
	}
}

func TestComputeMetadataBoostPrefersMatchingCropRegionStage(t *testing.T) {
	q := KnowledgeQuery{
		Query:       "blast lesions on leaves",
		Crop:        "Rice",
		Region:      "Tamil Nadu",
		GrowthStage: "Tillering",
		Domain:      "plant_pathology",
	}
	exact := KnowledgeCitation{
		Crop:        "Rice",
		Region:      "Tamil Nadu",
		GrowthStage: "Tillering to Heading",
		Domain:      "plant_pathology",
	}
	other := KnowledgeCitation{
		Crop:   "Tomato",
		Region: "Karnataka",
		Domain: "post_harvest_management",
	}
	if computeMetadataBoost(q, exact) <= computeMetadataBoost(q, other) {
		t.Fatalf("expected matching metadata boost (%v) > unrelated (%v)",
			computeMetadataBoost(q, exact), computeMetadataBoost(q, other))
	}
}

func TestHybridRAGBenchmarkAgainstLiveKnowledgeBase(t *testing.T) {
	_ = godotenv.Load("../../.env")
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		t.Skip("DATABASE_URL not set; skipping live pgvector RAG benchmark")
	}
	ctx := context.Background()
	pool, err := database.NewPool(ctx, dsn)
	if err != nil {
		t.Skipf("unable to initialize pool: %v", err)
	}
	defer pool.Close()

	var count int
	if err := pool.QueryRow(ctx, "SELECT COUNT(*) FROM knowledge_chunks").Scan(&count); err != nil || count == 0 {
		t.Skipf("knowledge_chunks unavailable or empty (count=%d, err=%v)", count, err)
	}

	evalPath := filepath.Join("..", "..", "..", "..", "tests", "ai", "agri_rag_eval.json")
	raw, err := os.ReadFile(evalPath)
	if err != nil {
		t.Fatalf("failed reading eval file %s: %v", evalPath, err)
	}
	var cases []struct {
		ID                string   `json:"id"`
		Query             string   `json:"query"`
		Crop              string   `json:"crop"`
		Region            string   `json:"region"`
		ExpectedSlugs     []string `json:"expected_slugs"`
		ExpectedSourceOrg string   `json:"expected_source_org"`
	}
	if err := json.Unmarshal(raw, &cases); err != nil {
		t.Fatalf("failed parsing eval JSON: %v", err)
	}

	svc := NewKnowledgeService(pool)
	hitsAt1 := 0
	hitsAt3 := 0
	for _, tc := range cases {
		res, err := svc.HybridSearch(ctx, KnowledgeQuery{
			Query:  tc.Query,
			Crop:   tc.Crop,
			Region: tc.Region,
			Limit:  3,
		})
		if err != nil {
			t.Fatalf("%s search failed: %v", tc.ID, err)
		}
		if len(res) == 0 {
			t.Errorf("%s returned zero results", tc.ID)
			continue
		}
		// Ensure citations are never fabricated (non-empty URL + source + record UUID)
		for _, c := range res {
			if c.RecordID == "" || c.ChunkID == "" || c.URL == "" || c.SourceOrg == "" {
				t.Errorf("%s incomplete citation fields: %+v", tc.ID, c)
			}
		}
		foundTop3 := false
		for idx, c := range res {
			for _, exp := range tc.ExpectedSlugs {
				if c.RecordSlug == exp {
					foundTop3 = true
					if idx == 0 {
						hitsAt1++
					}
					break
				}
			}
		}
		if foundTop3 {
			hitsAt3++
		} else {
			t.Errorf("%s expected %v in top-3, got [%s, %s, %s]",
				tc.ID, tc.ExpectedSlugs, res[0].RecordSlug, safeSlug(res, 1), safeSlug(res, 2))
		}
	}
	recall3 := float64(hitsAt3) / float64(len(cases))
	recall1 := float64(hitsAt1) / float64(len(cases))
	t.Logf("Agri RAG Eval: n=%d Recall@1=%.2f Recall@3=%.2f", len(cases), recall1, recall3)
	if recall3 < 0.90 {
		t.Fatalf("Recall@3 too low: %.2f (want >= 0.90)", recall3)
	}
}

func safeSlug(res []KnowledgeCitation, i int) string {
	if i >= len(res) {
		return ""
	}
	return res[i].RecordSlug
}
