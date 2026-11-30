package services

import (
	"context"
	"fmt"
	"hash/fnv"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/jackc/pgx/v5/pgxpool"
)

const KnowledgeEmbedDim = 384

var knTokenRe = regexp.MustCompile(`[a-z0-9\x{0900}-\x{097f}\x{0b80}-\x{0bff}\x{0c80}-\x{0cff}]+`)

var knSynonyms = map[string]string{
	"rice":       "paddy rice_crop flooded",
	"paddy":      "paddy rice_crop flooded",
	"tomato":     "tomato solanaceae_crop",
	"cotton":     "cotton_crop fibre_crop",
	"sugarcane":  "sugarcane_crop",
	"ragi":       "ragi finger_millet millet",
	"moisture":   "soil_water moisture_content",
	"water":      "irrigation soil_water moisture_content",
	"irrigation": "irrigation watering soil_water",
	"watering":   "irrigation watering soil_water",
	"rain":       "rainfall precipitation monsoon",
	"rainfall":   "rainfall precipitation monsoon",
	"fertilizer": "fertilizer nutrient npk_dose",
	"urea":       "nitrogen urea fertilizer nutrient",
	"dap":        "phosphorus dap fertilizer nutrient",
	"potash":     "potassium mop potash fertilizer",
	"mop":        "potassium mop potash fertilizer",
	"disease":    "pathology disease infection leaf_spot",
	"blight":     "pathology disease blight fungal",
	"blast":      "pathology disease blast rice_fungal",
	"pest":       "insect pest infestation",
	"yellow":     "chlorosis yellowing nutrient_deficiency",
	"yellowing":  "chlorosis yellowing nutrient_deficiency",
	"rotation":   "crop_rotation intercrop sequence",
	"scheme":     "subsidy government_scheme insurance",
}

func knFNV1a32(data string) uint32 {
	h := fnv.New32a()
	_, _ = h.Write([]byte(data))
	return h.Sum32()
}

func addKNFeature(vec []float64, feat string, weight float64) {
	h1 := knFNV1a32(feat)
	idx := int(h1 % KnowledgeEmbedDim)
	sign := 1.0
	if (h1>>31)&1 != 0 {
		sign = -1.0
	}
	vec[idx] += sign * weight
}

func isASCIIWord(s string) bool {
	for _, r := range s {
		if r > unicode.MaxASCII {
			return false
		}
	}
	return true
}

// EmbedText384 computes a deterministic L2-normalized 384-dim semantic feature vector
// matching services/agri-knowledge/embedder.py so pgvector cosine queries align cleanly.
func EmbedText384(text string) []float64 {
	vec := make([]float64, KnowledgeEmbedDim)
	tokens := knTokenRe.FindAllString(strings.ToLower(text), -1)
	expanded := make([]string, 0, len(tokens)*2)
	for _, tok := range tokens {
		expanded = append(expanded, tok)
		if syn, ok := knSynonyms[tok]; ok {
			expanded = append(expanded, strings.Fields(syn)...)
		}
	}

	for _, tok := range expanded {
		addKNFeature(vec, "w:"+tok, 1.0)
		if len(tok) >= 4 && isASCIIWord(tok) {
			for i := 0; i <= len(tok)-3; i++ {
				addKNFeature(vec, "c3:"+tok[i:i+3], 0.25)
			}
		}
	}
	for i := 0; i < len(tokens)-1; i++ {
		addKNFeature(vec, "b:"+tokens[i]+"_"+tokens[i+1], 0.75)
	}

	var sumSq float64
	for _, v := range vec {
		sumSq += v * v
	}
	norm := math.Sqrt(sumSq)
	if norm > 1e-9 {
		for i, v := range vec {
			vec[i] = math.Round((v/norm)*1e6) / 1e6
		}
	}
	return vec
}

// FormatPGVector formats a float slice into pgvector text syntax `[v0,v1,...]`.
func FormatPGVector(vec []float64) string {
	var b strings.Builder
	b.Grow(len(vec) * 10)
	b.WriteByte('[')
	for i, v := range vec {
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteString(strconv.FormatFloat(v, 'f', 6, 64))
	}
	b.WriteByte(']')
	return b.String()
}

type KnowledgeQuery struct {
	Query       string `json:"query"`
	Crop        string `json:"crop,omitempty"`
	Region      string `json:"region,omitempty"`
	Domain      string `json:"domain,omitempty"`
	GrowthStage string `json:"growth_stage,omitempty"`
	SoilType    string `json:"soil_type,omitempty"`
	Limit       int    `json:"limit,omitempty"`
}

type KnowledgeCitation struct {
	RecordID          string  `json:"record_id"`
	ChunkID           string  `json:"chunk_id"`
	RecordSlug        string  `json:"record_slug"`
	Domain            string  `json:"domain"`
	Crop              string  `json:"crop,omitempty"`
	Region            string  `json:"region"`
	GrowthStage       string  `json:"growth_stage,omitempty"`
	SoilType          string  `json:"soil_type,omitempty"`
	SourceOrg         string  `json:"source_org"`
	Title             string  `json:"title"`
	URL               string  `json:"url"`
	LicenseStatus     string  `json:"license_status"`
	ConfidenceQuality string  `json:"confidence_quality"`
	GroundingType     string  `json:"grounding_type"` // verified_source | general_knowledge
	Excerpt           string  `json:"excerpt"`
	LastVerifiedAt    *string `json:"last_verified_at,omitempty"`
	FreshnessWarning  bool    `json:"freshness_warning,omitempty"`
	VectorScore       float64 `json:"vector_score"`
	KeywordScore      float64 `json:"keyword_score"`
	MetadataBoost     float64 `json:"metadata_boost"`
	RelevanceScore    float64 `json:"relevance_score"`
}

type KnowledgeSourceSummary struct {
	ID            string  `json:"id"`
	SourceOrg     string  `json:"source_org"`
	Title         string  `json:"title"`
	LicenseStatus string  `json:"license_status"`
	Region        string  `json:"region"`
	URL           string  `json:"url"`
	VerifiedAt    *string `json:"verified_at,omitempty"`
	RecordCount   int     `json:"record_count"`
	ChunkCount    int     `json:"chunk_count"`
}

type KnowledgeService struct {
	Pool *pgxpool.Pool
}

func NewKnowledgeService(pool *pgxpool.Pool) *KnowledgeService {
	return &KnowledgeService{Pool: pool}
}

// HybridSearch executes combined pgvector cosine + PostgreSQL BM25 full-text + trigram
// ranking with reciprocal rank fusion and crop/region/stage metadata boosts.
func (s *KnowledgeService) HybridSearch(ctx context.Context, q KnowledgeQuery) ([]KnowledgeCitation, error) {
	if s == nil || s.Pool == nil || strings.TrimSpace(q.Query) == "" {
		return []KnowledgeCitation{}, nil
	}
	limit := q.Limit
	if limit <= 0 {
		limit = 5
	}
	if limit > 12 {
		limit = 12
	}

	embedInput := strings.TrimSpace(strings.Join([]string{q.Crop, q.Domain, q.Region, q.GrowthStage, q.Query}, " "))
	vecStr := FormatPGVector(EmbedText384(embedInput))

	// Fetch a candidate pool larger than limit for accurate RRF + metadata reranking.
	candidateLimit := 24
	rows, err := s.Pool.Query(ctx, `
		WITH params AS (
			SELECT $1::vector AS qvec,
			       websearch_to_tsquery('english', $2) AS qts,
			       $2::text AS qtxt
		),
		candidates AS (
			SELECT
				kr.id::text AS record_id,
				kc.id::text AS chunk_id,
				kr.record_slug,
				kc.domain,
				kc.crop,
				kc.region,
				kc.growth_stage,
				kc.soil_type,
				ks.source_org,
				ks.title,
				ks.url,
				ks.license_status,
				kr.confidence_quality,
				kc.chunk_text,
				kr.last_verified_at,
				COALESCE(1.0 - (kc.embedding <=> p.qvec), 0.0) AS vec_score,
				COALESCE(ts_rank_cd(kc.content_tsv, p.qts), 0.0)::double precision AS bm25_score,
				COALESCE(similarity(kc.chunk_text, p.qtxt), 0.0)::double precision AS trgm_score
			FROM knowledge_chunks kc
			JOIN knowledge_records kr ON kr.id = kc.record_id
			JOIN knowledge_sources ks ON ks.id = kr.source_id
			CROSS JOIN params p
			WHERE ks.active = TRUE
			  AND ($3::text = '' OR kc.domain = $3::text)
			ORDER BY (
				COALESCE(1.0 - (kc.embedding <=> p.qvec), 0.0) * 0.55 +
				LEAST(1.0, COALESCE(ts_rank_cd(kc.content_tsv, p.qts), 0.0) * 2.5) * 0.35 +
				COALESCE(similarity(kc.chunk_text, p.qtxt), 0.0) * 0.10
			) DESC
			LIMIT $4
		)
		SELECT record_id, chunk_id, record_slug, domain, crop, region, growth_stage, soil_type,
		       source_org, title, url, license_status, confidence_quality, chunk_text,
		       last_verified_at, vec_score, bm25_score, trgm_score
		FROM candidates
	`, vecStr, strings.TrimSpace(q.Query), strings.TrimSpace(q.Domain), candidateLimit)
	if err != nil {
		return nil, fmt.Errorf("knowledge hybrid search: %w", err)
	}
	defer rows.Close()

	type rawHit struct {
		cit       KnowledgeCitation
		trgmScore float64
	}
	hits := make([]rawHit, 0, candidateLimit)
	now := time.Now().UTC()

	for rows.Next() {
		var h rawHit
		var verifiedAt *time.Time
		if scanErr := rows.Scan(
			&h.cit.RecordID,
			&h.cit.ChunkID,
			&h.cit.RecordSlug,
			&h.cit.Domain,
			&h.cit.Crop,
			&h.cit.Region,
			&h.cit.GrowthStage,
			&h.cit.SoilType,
			&h.cit.SourceOrg,
			&h.cit.Title,
			&h.cit.URL,
			&h.cit.LicenseStatus,
			&h.cit.ConfidenceQuality,
			&h.cit.Excerpt,
			&verifiedAt,
			&h.cit.VectorScore,
			&h.cit.KeywordScore,
			&h.trgmScore,
		); scanErr != nil {
			return nil, scanErr
		}
		if verifiedAt != nil {
			iso := verifiedAt.UTC().Format(time.RFC3339)
			h.cit.LastVerifiedAt = &iso
			if now.Sub(*verifiedAt) > 365*24*time.Hour {
				h.cit.FreshnessWarning = true
			}
		}
		h.cit.MetadataBoost = computeMetadataBoost(q, h.cit)
		hits = append(hits, h)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	if len(hits) == 0 {
		return []KnowledgeCitation{}, nil
	}

	// Compute Reciprocal Rank Fusion over vector + BM25 signals plus metadata alignment
	vecOrder := make([]int, len(hits))
	bmOrder := make([]int, len(hits))
	for i := range hits {
		vecOrder[i] = i
		bmOrder[i] = i
	}
	sort.Slice(vecOrder, func(i, j int) bool { return hits[vecOrder[i]].cit.VectorScore > hits[vecOrder[j]].cit.VectorScore })
	sort.Slice(bmOrder, func(i, j int) bool { return hits[bmOrder[i]].cit.KeywordScore > hits[bmOrder[j]].cit.KeywordScore })

	vecRank := make([]int, len(hits))
	bmRank := make([]int, len(hits))
	for r, idx := range vecOrder {
		vecRank[idx] = r + 1
	}
	for r, idx := range bmOrder {
		bmRank[idx] = r + 1
	}

	const rrfK = 20.0
	for i := range hits {
		rrf := 1.0/(rrfK+float64(vecRank[i])) + 1.0/(rrfK+float64(bmRank[i]))
		score := hits[i].cit.VectorScore*0.42 +
			math.Min(1.0, hits[i].cit.KeywordScore*2.2)*0.33 +
			hits[i].trgmScore*0.15 +
			rrf*3.0 +
			hits[i].cit.MetadataBoost
		hits[i].cit.RelevanceScore = PyRound(score, 4)
		hits[i].cit.VectorScore = PyRound(hits[i].cit.VectorScore, 4)
		hits[i].cit.KeywordScore = PyRound(hits[i].cit.KeywordScore, 4)
		hits[i].cit.MetadataBoost = PyRound(hits[i].cit.MetadataBoost, 4)
		if hits[i].cit.RelevanceScore >= 0.30 && (hits[i].cit.ConfidenceQuality == "peer_reviewed" || hits[i].cit.ConfidenceQuality == "extension_manual" || hits[i].cit.ConfidenceQuality == "government_advisory") {
			hits[i].cit.GroundingType = "verified_source"
		} else {
			hits[i].cit.GroundingType = "general_knowledge"
		}
	}

	sort.Slice(hits, func(i, j int) bool {
		return hits[i].cit.RelevanceScore > hits[j].cit.RelevanceScore
	})

	// Deduplicate multiple chunks from the same record unless fewer than limit unique records exist
	out := make([]KnowledgeCitation, 0, limit)
	seenRecords := map[string]bool{}
	for _, h := range hits {
		if h.cit.VectorScore < 0.05 && h.cit.KeywordScore <= 0 && h.cit.MetadataBoost <= 0 {
			continue
		}
		if seenRecords[h.cit.RecordID] {
			continue
		}
		seenRecords[h.cit.RecordID] = true
		out = append(out, h.cit)
		if len(out) >= limit {
			break
		}
	}
	return out, nil
}

func computeMetadataBoost(q KnowledgeQuery, c KnowledgeCitation) float64 {
	var boost float64
	if q.Crop != "" && c.Crop != "" {
		if strings.Contains(strings.ToLower(c.Crop), strings.ToLower(strings.TrimSpace(q.Crop))) {
			boost += 0.25
		}
	}
	if q.Region != "" && c.Region != "" {
		qr := strings.ToLower(strings.TrimSpace(q.Region))
		cr := strings.ToLower(c.Region)
		if strings.Contains(cr, qr) || strings.Contains(qr, cr) {
			boost += 0.14
		}
	}
	if q.GrowthStage != "" && c.GrowthStage != "" {
		if strings.Contains(strings.ToLower(c.GrowthStage), strings.ToLower(strings.TrimSpace(q.GrowthStage))) {
			boost += 0.12
		}
	}
	if q.SoilType != "" && c.SoilType != "" {
		if strings.Contains(strings.ToLower(c.SoilType), strings.ToLower(strings.TrimSpace(q.SoilType))) {
			boost += 0.10
		}
	}
	if q.Domain != "" && strings.EqualFold(q.Domain, c.Domain) {
		boost += 0.15
	}
	return boost
}

// ListSources returns every active authoritative agricultural source with indexed record & chunk counts.
func (s *KnowledgeService) ListSources(ctx context.Context) ([]KnowledgeSourceSummary, error) {
	if s == nil || s.Pool == nil {
		return []KnowledgeSourceSummary{}, nil
	}
	rows, err := s.Pool.Query(ctx, `
		SELECT ks.id::text, ks.source_org, ks.title, ks.license_status, ks.region, ks.url, ks.verified_at,
		       COUNT(DISTINCT kr.id) AS rec_cnt,
		       COUNT(kc.id) AS chunk_cnt
		FROM knowledge_sources ks
		LEFT JOIN knowledge_records kr ON kr.source_id = ks.id
		LEFT JOIN knowledge_chunks kc ON kc.record_id = kr.id
		WHERE ks.active = TRUE
		GROUP BY ks.id
		ORDER BY ks.source_org, ks.title
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []KnowledgeSourceSummary{}
	for rows.Next() {
		var src KnowledgeSourceSummary
		var verified *time.Time
		if scanErr := rows.Scan(&src.ID, &src.SourceOrg, &src.Title, &src.LicenseStatus, &src.Region, &src.URL, &verified, &src.RecordCount, &src.ChunkCount); scanErr != nil {
			return nil, scanErr
		}
		if verified != nil {
			iso := verified.UTC().Format(time.RFC3339)
			src.VerifiedAt = &iso
		}
		out = append(out, src)
	}
	return out, rows.Err()
}

// RecordCitations stores verified RAG citations linked to a request in one single SQL round-trip.
func (s *KnowledgeService) RecordCitations(ctx context.Context, requestID, userID string, citations []KnowledgeCitation) {
	if s == nil || s.Pool == nil || len(citations) == 0 || requestID == "" {
		return
	}
	reqIDs := make([]string, len(citations))
	userIDs := make([]string, len(citations))
	recIDs := make([]string, len(citations))
	chunkIDs := make([]string, len(citations))
	orgs := make([]string, len(citations))
	titles := make([]string, len(citations))
	urls := make([]string, len(citations))
	modes := make([]string, len(citations))
	scores := make([]float64, len(citations))
	for i, c := range citations {
		reqIDs[i] = requestID
		userIDs[i] = userID
		recIDs[i] = c.RecordID
		chunkIDs[i] = c.ChunkID
		orgs[i] = c.SourceOrg
		titles[i] = c.Title
		urls[i] = c.URL
		modes[i] = c.GroundingType
		scores[i] = c.RelevanceScore
	}
	_, _ = s.Pool.Exec(ctx, `
		INSERT INTO ai_citations (request_id, user_id, record_id, chunk_id, source_org, title, url, grounding_type, relevance_score)
		SELECT r.req_id,
		       NULLIF(r.uid, '')::uuid,
		       NULLIF(r.rid, '')::uuid,
		       NULLIF(r.cid, '')::uuid,
		       r.org, r.title, r.url, r.mode, r.score
		FROM UNNEST($1::text[], $2::text[], $3::text[], $4::text[], $5::text[], $6::text[], $7::text[], $8::text[], $9::double precision[])
		     AS r(req_id, uid, rid, cid, org, title, url, mode, score)
	`, reqIDs, userIDs, recIDs, chunkIDs, orgs, titles, urls, modes, scores)
}
