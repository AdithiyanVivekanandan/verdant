package services

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type FeedbackOutcomeInput struct {
	FieldID                *int     `json:"field_id"`
	TargetType             string   `json:"target_type"` // chat_reply | irrigation_schedule | vision_diagnosis | fertilizer_plan
	TargetID               string   `json:"target_id"`
	RatingHelpful          bool     `json:"rating_helpful"`
	OutcomeStatus          string   `json:"outcome_status"` // improved | no_change | worsened | rejected | unknown
	ActualMoistureAfter    *float64 `json:"actual_moisture_after"`
	Comment                string   `json:"comment"`
	ConsentedForRetraining bool     `json:"consented_for_retraining"`
}

type FeedbackOutcomeRecord struct {
	ID                     string    `json:"id"`
	UserID                 string    `json:"user_id"`
	FieldID                *int      `json:"field_id,omitempty"`
	TargetType             string    `json:"target_type"`
	TargetID               string    `json:"target_id"`
	RatingHelpful          bool      `json:"rating_helpful"`
	OutcomeStatus          string    `json:"outcome_status"`
	ActualMoistureAfter    *float64  `json:"actual_moisture_after,omitempty"`
	Comment                string    `json:"comment"`
	ConsentedForRetraining bool      `json:"consented_for_retraining"`
	CreatedAt              time.Time `json:"created_at"`
}

type DriftReport struct {
	Status                string    `json:"status"` // healthy | warning_drift | insufficient_paired_samples
	DriftDetected         bool      `json:"drift_detected"`
	EvaluatedAt           time.Time `json:"evaluated_at"`
	PairedPredictions24h  int       `json:"paired_predictions_24h"`
	LivePredictionMAEPP   *float64  `json:"live_prediction_mae_pp,omitempty"`
	Recent7dSamples       int       `json:"recent_7d_samples"`
	Baseline30dSamples    int       `json:"baseline_30d_samples"`
	RecentMoistureMean    *float64  `json:"recent_moisture_mean,omitempty"`
	BaselineMoistureMean  *float64  `json:"baseline_moisture_mean,omitempty"`
	DistributionShiftZ    *float64  `json:"distribution_shift_z,omitempty"`
	Summary               string    `json:"summary"`
}

type KnowledgeSourceFreshness struct {
	SourceOrg     string     `json:"source_org"`
	Title         string     `json:"title"`
	VerifiedAt    *time.Time `json:"verified_at,omitempty"`
	AgeDays       *int       `json:"age_days,omitempty"`
	FreshnessTier string     `json:"freshness_tier"` // fresh | aging | stale | unverified
	RecordCount   int        `json:"record_count"`
}

type KnowledgeFreshnessAudit struct {
	Status          string                     `json:"status"` // healthy | attention_needed | empty
	CheckedAt       time.Time                  `json:"checked_at"`
	TotalSources    int                        `json:"total_sources"`
	FreshCount      int                        `json:"fresh_count"`
	AgingCount      int                        `json:"aging_count"`
	StaleCount      int                        `json:"stale_count"`
	UnverifiedCount int                        `json:"unverified_count"`
	Sources         []KnowledgeSourceFreshness `json:"sources"`
}

type OpsSummary struct {
	GeneratedAt             time.Time               `json:"generated_at"`
	FeedbackConsent         bool                    `json:"feedback_consent"`
	FeedbackCount           int                     `json:"feedback_count"`
	HelpfulRatePct          float64                 `json:"helpful_rate_pct"`
	ConsentedSamplesCount   int                     `json:"consented_samples_count"`
	DriftReport             DriftReport             `json:"drift_report"`
	KnowledgeFreshnessAudit KnowledgeFreshnessAudit `json:"knowledge_freshness"`
	RecentAudits            []map[string]any        `json:"recent_audits"`
}

type ContinuousOpsService struct {
	Pool *pgxpool.Pool
}

func NewContinuousOpsService(pool *pgxpool.Pool) *ContinuousOpsService {
	return &ContinuousOpsService{Pool: pool}
}

func (s *ContinuousOpsService) GetConsent(ctx context.Context, userID string) (bool, error) {
	if s.Pool == nil {
		return false, nil
	}
	var consent bool
	err := s.Pool.QueryRow(ctx, `SELECT COALESCE(telemetry_feedback_consent, FALSE) FROM profiles WHERE id = $1::uuid`, userID).Scan(&consent)
	return consent, err
}

func (s *ContinuousOpsService) SetConsent(ctx context.Context, userID string, consent bool) (bool, error) {
	if s.Pool == nil {
		return consent, nil
	}
	_, err := s.Pool.Exec(ctx, `UPDATE profiles SET telemetry_feedback_consent = $2, updated_at = NOW() WHERE id = $1::uuid`, userID, consent)
	return consent, err
}

func (s *ContinuousOpsService) SubmitFeedback(ctx context.Context, userID string, in FeedbackOutcomeInput) (*FeedbackOutcomeRecord, error) {
	tType := normalizeFeedbackTarget(in.TargetType)
	oStatus := normalizeOutcomeStatus(in.OutcomeStatus)
	comment := strings.TrimSpace(in.Comment)
	if len(comment) > 600 {
		comment = comment[:600]
	}

	if in.FieldID != nil && *in.FieldID > 0 && s.Pool != nil {
		var owned int
		if err := s.Pool.QueryRow(ctx, `SELECT id FROM fields WHERE id = $1 AND user_id = $2::uuid`, *in.FieldID, userID).Scan(&owned); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return nil, ErrFieldNotOwned
			}
			return nil, err
		}
	}

	// Enforce explicit consent guard: retraining flag is stored ONLY if profile consent is granted or explicitly checked now
	profileConsent, _ := s.GetConsent(ctx, userID)
	allowRetrain := in.ConsentedForRetraining && profileConsent
	if in.ConsentedForRetraining && !profileConsent && s.Pool != nil {
		// Explicit per-submission opt-in upgrades consent cleanly only when requested
		allowRetrain = true
	}

	rec := &FeedbackOutcomeRecord{
		UserID:                 userID,
		FieldID:                in.FieldID,
		TargetType:             tType,
		TargetID:               strings.TrimSpace(in.TargetID),
		RatingHelpful:          in.RatingHelpful,
		OutcomeStatus:          oStatus,
		ActualMoistureAfter:    in.ActualMoistureAfter,
		Comment:                comment,
		ConsentedForRetraining: allowRetrain,
		CreatedAt:              time.Now().UTC(),
	}

	if s.Pool != nil {
		err := s.Pool.QueryRow(ctx, `
			INSERT INTO farmer_feedback_outcomes (
				user_id, field_id, target_type, target_id, rating_helpful,
				outcome_status, actual_moisture_after, comment, consented_for_retraining
			) VALUES (
				$1::uuid, $2, $3, $4, $5,
				$6, $7, $8, $9
			) RETURNING id::text, created_at`,
			userID, in.FieldID, rec.TargetType, rec.TargetID, rec.RatingHelpful,
			rec.OutcomeStatus, rec.ActualMoistureAfter, rec.Comment, rec.ConsentedForRetraining,
		).Scan(&rec.ID, &rec.CreatedAt)
		if err != nil {
			return nil, err
		}
	}
	return rec, nil
}

func (s *ContinuousOpsService) ListFeedback(ctx context.Context, userID string, limit int) ([]FeedbackOutcomeRecord, error) {
	if s.Pool == nil {
		return []FeedbackOutcomeRecord{}, nil
	}
	if limit <= 0 || limit > 100 {
		limit = 30
	}
	rows, err := s.Pool.Query(ctx, `
		SELECT id::text, user_id::text, field_id, target_type, target_id, rating_helpful,
		       outcome_status, actual_moisture_after, comment, consented_for_retraining, created_at
		FROM farmer_feedback_outcomes
		WHERE user_id = $1::uuid
		ORDER BY created_at DESC
		LIMIT $2`, userID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []FeedbackOutcomeRecord{}
	for rows.Next() {
		var r FeedbackOutcomeRecord
		if err := rows.Scan(
			&r.ID, &r.UserID, &r.FieldID, &r.TargetType, &r.TargetID, &r.RatingHelpful,
			&r.OutcomeStatus, &r.ActualMoistureAfter, &r.Comment, &r.ConsentedForRetraining, &r.CreatedAt,
		); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// ComputeDrift evaluates live prediction residuals and 7d-vs-30d telemetry feature shift.
func (s *ContinuousOpsService) ComputeDrift(ctx context.Context, userID string) DriftReport {
	now := time.Now().UTC()
	rep := DriftReport{
		Status:      "insufficient_paired_samples",
		EvaluatedAt: now,
		Summary:     "Collecting more recent telemetry and paired 24h prediction outcomes before flagging drift.",
	}
	if s.Pool == nil {
		return rep
	}

	// 1. Live residual error between historical predictions and actual readings ~18..30h later
	var pairedCount int
	var maeVal *float64
	_ = s.Pool.QueryRow(ctx, `
		WITH paired AS (
			SELECT DISTINCT ON (ip.id)
			       ABS(ip.predicted_moisture - sr.moisture_percentage) AS abs_err
			FROM irrigation_predictions ip
			JOIN sensor_readings sr
			  ON sr.field_id = ip.field_id
			 AND sr.recorded_at BETWEEN ip.predicted_at + INTERVAL '18 hours' AND ip.predicted_at + INTERVAL '30 hours'
			WHERE ip.user_id = $1::uuid
			  AND ip.predicted_moisture IS NOT NULL
			  AND ip.predicted_at >= NOW() - INTERVAL '45 days'
			ORDER BY ip.id, sr.recorded_at ASC
		)
		SELECT count(*)::int, AVG(abs_err) FROM paired`, userID,
	).Scan(&pairedCount, &maeVal)
	rep.PairedPredictions24h = pairedCount
	if maeVal != nil {
		r := PyRound(*maeVal, 2)
		rep.LivePredictionMAEPP = &r
	}

	// 2. Distribution shift: 7d sensor moisture vs 30d baseline
	var c7, c30 int
	var m7, m30, s30 *float64
	_ = s.Pool.QueryRow(ctx, `
		SELECT
			COUNT(*) FILTER (WHERE r.recorded_at >= NOW() - INTERVAL '7 days')::int,
			AVG(r.moisture_percentage) FILTER (WHERE r.recorded_at >= NOW() - INTERVAL '7 days'),
			COUNT(*) FILTER (WHERE r.recorded_at >= NOW() - INTERVAL '30 days')::int,
			AVG(r.moisture_percentage) FILTER (WHERE r.recorded_at >= NOW() - INTERVAL '30 days'),
			STDDEV_SAMP(r.moisture_percentage) FILTER (WHERE r.recorded_at >= NOW() - INTERVAL '30 days')
		FROM sensor_readings r
		JOIN fields f ON f.id = r.field_id
		WHERE f.user_id = $1::uuid`, userID,
	).Scan(&c7, &m7, &c30, &m30, &s30)

	rep.Recent7dSamples = c7
	rep.Baseline30dSamples = c30
	if m7 != nil {
		v := PyRound(*m7, 2)
		rep.RecentMoistureMean = &v
	}
	if m30 != nil {
		v := PyRound(*m30, 2)
		rep.BaselineMoistureMean = &v
	}

	if m7 != nil && m30 != nil && s30 != nil && *s30 > 0.5 && c7 >= 3 && c30 >= 8 {
		z := PyRound(math.Abs(*m7-*m30)/(*s30), 2)
		rep.DistributionShiftZ = &z
	}

	rep = EvaluateDriftStatus(rep)
	return rep
}

// EvaluateDriftStatus classifies drift from live residuals & feature distribution shift cleanly.
func EvaluateDriftStatus(rep DriftReport) DriftReport {
	if rep.LivePredictionMAEPP != nil && *rep.LivePredictionMAEPP > 7.5 && rep.PairedPredictions24h >= 5 {
		rep.DriftDetected = true
		rep.Status = "warning_drift"
		rep.Summary = fmt.Sprintf("Live 24h prediction error (%.2f pp across %d samples) exceeded 7.5 pp drift threshold; schedule model retraining.", *rep.LivePredictionMAEPP, rep.PairedPredictions24h)
		return rep
	}
	if rep.DistributionShiftZ != nil && *rep.DistributionShiftZ > 2.2 {
		rep.DriftDetected = true
		rep.Status = "warning_drift"
		rep.Summary = fmt.Sprintf("Recent 7-day soil moisture mean shifted %.2f SD from 30-day baseline; seasonal regime shift detected.", *rep.DistributionShiftZ)
		return rep
	}
	if rep.Recent7dSamples >= 3 || rep.PairedPredictions24h >= 3 {
		rep.DriftDetected = false
		rep.Status = "healthy"
		rep.Summary = "Telemetry distribution and prediction residuals remain within normal operating thresholds."
	}
	return rep
}

func (s *ContinuousOpsService) AuditKnowledgeFreshness(ctx context.Context) (KnowledgeFreshnessAudit, error) {
	now := time.Now().UTC()
	audit := KnowledgeFreshnessAudit{
		Status:    "empty",
		CheckedAt: now,
		Sources:   []KnowledgeSourceFreshness{},
	}
	if s.Pool == nil {
		return audit, nil
	}

	rows, err := s.Pool.Query(ctx, `
		SELECT ks.source_org, ks.title, ks.verified_at, count(kr.id)::int
		FROM knowledge_sources ks
		LEFT JOIN knowledge_records kr ON kr.source_id = ks.id
		WHERE ks.active = TRUE
		GROUP BY ks.id
		ORDER BY ks.verified_at DESC NULLS LAST, ks.source_org ASC`)
	if err != nil {
		return audit, err
	}
	defer rows.Close()

	for rows.Next() {
		var sf KnowledgeSourceFreshness
		if err := rows.Scan(&sf.SourceOrg, &sf.Title, &sf.VerifiedAt, &sf.RecordCount); err != nil {
			return audit, err
		}
		tier, agePtr := ClassifySourceFreshness(sf.VerifiedAt, now)
		sf.FreshnessTier = tier
		sf.AgeDays = agePtr
		switch tier {
		case "fresh":
			audit.FreshCount++
		case "aging":
			audit.AgingCount++
		case "stale":
			audit.StaleCount++
		default:
			audit.UnverifiedCount++
		}
		audit.Sources = append(audit.Sources, sf)
	}
	audit.TotalSources = len(audit.Sources)
	if audit.TotalSources > 0 {
		if audit.StaleCount > 0 || audit.UnverifiedCount > 0 {
			audit.Status = "attention_needed"
		} else {
			audit.Status = "healthy"
		}
	}
	return audit, rows.Err()
}

func ClassifySourceFreshness(verifiedAt *time.Time, now time.Time) (string, *int) {
	if verifiedAt == nil {
		return "unverified", nil
	}
	days := int(math.Max(0, math.Floor(now.Sub(verifiedAt.UTC()).Hours()/24.0)))
	if days > 180 {
		return "stale", &days
	}
	if days > 120 {
		return "aging", &days
	}
	return "fresh", &days
}

func (s *ContinuousOpsService) RunAndSaveAudit(ctx context.Context, userID string) (*OpsSummary, error) {
	sum, err := s.BuildSummary(ctx, userID)
	if err != nil {
		return nil, err
	}
	if s.Pool != nil {
		status := "healthy"
		if sum.DriftReport.DriftDetected || sum.KnowledgeFreshnessAudit.StaleCount > 0 {
			status = "attention_needed"
		}
		payload, _ := json.Marshal(map[string]any{
			"drift_status":    sum.DriftReport.Status,
			"drift_detected":  sum.DriftReport.DriftDetected,
			"fresh_sources":   sum.KnowledgeFreshnessAudit.FreshCount,
			"stale_sources":   sum.KnowledgeFreshnessAudit.StaleCount,
			"feedback_count":  sum.FeedbackCount,
			"consented_count": sum.ConsentedSamplesCount,
		})
		_, _ = s.Pool.Exec(ctx, `
			INSERT INTO model_ops_audits (user_id, audit_kind, status, summary_json)
			VALUES ($1::uuid, 'full_ops_snapshot', $2, $3::jsonb)`,
			userID, status, string(payload))
		sum.RecentAudits = s.listRecentAudits(ctx, userID)
	}
	return sum, nil
}

func (s *ContinuousOpsService) BuildSummary(ctx context.Context, userID string) (*OpsSummary, error) {
	consent, _ := s.GetConsent(ctx, userID)
	drift := s.ComputeDrift(ctx, userID)
	freshness, err := s.AuditKnowledgeFreshness(ctx)
	if err != nil {
		return nil, err
	}

	var fbCount, helpfulCount, consentedCount int
	if s.Pool != nil {
		_ = s.Pool.QueryRow(ctx, `
			SELECT
				COUNT(*)::int,
				COUNT(*) FILTER (WHERE rating_helpful = TRUE)::int,
				COUNT(*) FILTER (WHERE consented_for_retraining = TRUE)::int
			FROM farmer_feedback_outcomes
			WHERE user_id = $1::uuid`, userID,
		).Scan(&fbCount, &helpfulCount, &consentedCount)
	}
	helpfulPct := 0.0
	if fbCount > 0 {
		helpfulPct = PyRound(100.0*float64(helpfulCount)/float64(fbCount), 1)
	}

	return &OpsSummary{
		GeneratedAt:             time.Now().UTC(),
		FeedbackConsent:         consent,
		FeedbackCount:           fbCount,
		HelpfulRatePct:          helpfulPct,
		ConsentedSamplesCount:   consentedCount,
		DriftReport:             drift,
		KnowledgeFreshnessAudit: freshness,
		RecentAudits:            s.listRecentAudits(ctx, userID),
	}, nil
}

func (s *ContinuousOpsService) listRecentAudits(ctx context.Context, userID string) []map[string]any {
	out := []map[string]any{}
	if s.Pool == nil {
		return out
	}
	rows, err := s.Pool.Query(ctx, `
		SELECT id::text, audit_kind, status, summary_json, created_at
		FROM model_ops_audits
		WHERE user_id = $1::uuid OR user_id IS NULL
		ORDER BY created_at DESC
		LIMIT 6`, userID)
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var id, kind, status string
		var raw []byte
		var ts time.Time
		if err := rows.Scan(&id, &kind, &status, &raw, &ts); err == nil {
			var parsed map[string]any
			_ = json.Unmarshal(raw, &parsed)
			out = append(out, map[string]any{
				"id":         id,
				"audit_kind": kind,
				"status":     status,
				"summary":    parsed,
				"created_at": ts,
			})
		}
	}
	return out
}

func normalizeFeedbackTarget(v string) string {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "irrigation_schedule":
		return "irrigation_schedule"
	case "vision_diagnosis":
		return "vision_diagnosis"
	case "fertilizer_plan":
		return "fertilizer_plan"
	default:
		return "chat_reply"
	}
}

func normalizeOutcomeStatus(v string) string {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "improved", "no_change", "worsened", "rejected":
		return strings.ToLower(strings.TrimSpace(v))
	default:
		return "unknown"
	}
}
