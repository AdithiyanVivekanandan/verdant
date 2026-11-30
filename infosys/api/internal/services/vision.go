package services

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"verdant/api/internal/config"
)

const MaxVisionUploadBytes = 8 * 1024 * 1024

var (
	ErrUnsupportedImageType = errors.New("unsupported image format: only JPEG, PNG, and WEBP are allowed")
	ErrImageTooLarge        = errors.New("image exceeds maximum size of 8 MB")
	ErrEmptyImage           = errors.New("image file is empty")
	ErrFieldNotOwned        = errors.New("field not found or not owned by user")
)

type VisionService struct {
	Cfg         *config.Config
	Pool        *pgxpool.Pool
	Knowledge   *KnowledgeService
	AnalyzerCmd string
	StorageDir  string
}

type DiagnosisAlternative struct {
	Issue      string  `json:"issue"`
	Confidence float64 `json:"confidence"`
	Severity   string  `json:"severity"`
}

type DiagnosisResult struct {
	ID                   string                 `json:"id"`
	UserID               string                 `json:"user_id"`
	FieldID              *int                   `json:"field_id,omitempty"`
	MessageID            *string                `json:"message_id,omitempty"`
	StoragePath          string                 `json:"storage_path"`
	OriginalFilename     string                 `json:"original_filename"`
	MimeType             string                 `json:"mime_type"`
	FileBytes            int                    `json:"file_bytes"`
	WidthPx              int                    `json:"width_px"`
	HeightPx             int                    `json:"height_px"`
	BlurScore            float64                `json:"blur_score"`
	BrightnessScore      float64                `json:"brightness_score"`
	QualityPassed        bool                   `json:"quality_passed"`
	QualityIssues        []string               `json:"quality_issues"`
	DetectedCrop         string                 `json:"detected_crop"`
	PrimaryIssue         string                 `json:"primary_issue"`
	Alternatives         []DiagnosisAlternative `json:"alternatives"`
	Confidence           float64                `json:"confidence"`
	Severity             string                 `json:"severity"`
	InsufficientEvidence bool                   `json:"insufficient_evidence"`
	AdvisorySummary      string                 `json:"advisory_summary"`
	Citations            []KnowledgeCitation    `json:"citations"`
	Telemetry            map[string]float64     `json:"telemetry,omitempty"`
	CreatedAt            time.Time              `json:"created_at"`
}

func NewVisionService(cfg *config.Config, pool *pgxpool.Pool, ks *KnowledgeService) *VisionService {
	storageDir := filepath.Join(os.TempDir(), "verdant-vision")
	_ = os.MkdirAll(storageDir, 0o700)
	return &VisionService{
		Cfg:         cfg,
		Pool:        pool,
		Knowledge:   ks,
		AnalyzerCmd: locateVisionAnalyzer(),
		StorageDir:  storageDir,
	}
}

func locateVisionAnalyzer() string {
	candidates := []string{
		filepath.Join("services", "vision", "analyze.py"),
		filepath.Join("..", "services", "vision", "analyze.py"),
		filepath.Join("..", "..", "services", "vision", "analyze.py"),
		"/home/r1phun73r/Documents/College-year-3/internship/services/vision/analyze.py",
	}
	for _, p := range candidates {
		if info, err := os.Stat(p); err == nil && !info.IsDir() {
			return p
		}
	}
	return "services/vision/analyze.py"
}

// ValidateVisionImage enforces size limits and inspects actual magic bytes rather than trusting filename or header.
func ValidateVisionImage(raw []byte) (string, string, error) {
	if len(raw) == 0 {
		return "", "", ErrEmptyImage
	}
	if len(raw) > MaxVisionUploadBytes {
		return "", "", ErrImageTooLarge
	}
	detected := http.DetectContentType(raw)
	switch detected {
	case "image/jpeg":
		return "image/jpeg", ".jpg", nil
	case "image/png":
		return "image/png", ".png", nil
	case "image/webp":
		return "image/webp", ".webp", nil
	}
	if len(raw) >= 12 && string(raw[0:4]) == "RIFF" && string(raw[8:12]) == "WEBP" {
		return "image/webp", ".webp", nil
	}
	return "", "", ErrUnsupportedImageType
}

func newVisionUUID() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return fmt.Sprintf("%s-%s-%s-%s-%s",
		hex.EncodeToString(b[0:4]),
		hex.EncodeToString(b[4:6]),
		hex.EncodeToString(b[6:8]),
		hex.EncodeToString(b[8:10]),
		hex.EncodeToString(b[10:16]),
	)
}

type pyAnalyzeOutput struct {
	WidthPx              int                    `json:"width_px"`
	HeightPx             int                    `json:"height_px"`
	BlurScore            float64                `json:"blur_score"`
	BrightnessScore      float64                `json:"brightness_score"`
	QualityPassed        bool                   `json:"quality_passed"`
	QualityIssues        []string               `json:"quality_issues"`
	DetectedCrop         string                 `json:"detected_crop"`
	PrimaryIssue         string                 `json:"primary_issue"`
	Alternatives         []DiagnosisAlternative `json:"alternatives"`
	Confidence           float64                `json:"confidence"`
	Severity             string                 `json:"severity"`
	InsufficientEvidence bool                   `json:"insufficient_evidence"`
	AdvisorySummary      string                 `json:"advisory_summary"`
	Telemetry            map[string]float64     `json:"telemetry"`
	Error                string                 `json:"error"`
}

func (s *VisionService) CreateSignedUploadURL(ctx context.Context, userID, filename, mimeType string, fileBytes int) (map[string]any, error) {
	if fileBytes <= 0 || fileBytes > MaxVisionUploadBytes {
		return nil, ErrImageTooLarge
	}
	mimeClean := strings.ToLower(strings.TrimSpace(mimeType))
	var ext string
	switch mimeClean {
	case "image/jpeg", "image/jpg":
		mimeClean = "image/jpeg"
		ext = ".jpg"
	case "image/png":
		ext = ".png"
	case "image/webp":
		ext = ".webp"
	default:
		return nil, ErrUnsupportedImageType
	}
	objectPath := fmt.Sprintf("%s/%s%s", userID, newVisionUUID(), ext)

	resp := map[string]any{
		"object_path":      objectPath,
		"bucket":           "crop-photos",
		"mime_type":        mimeClean,
		"max_bytes":        MaxVisionUploadBytes,
		"direct_endpoint":  "/api/v1/vision/diagnose",
		"upload_strategy":  "multipart_direct",
		"original_name":    filepath.Base(strings.TrimSpace(filename)),
	}

	if s.Cfg != nil && strings.TrimSpace(s.Cfg.SupabaseURL) != "" && strings.TrimSpace(s.Cfg.SupabaseServiceRoleKey) != "" {
		signURL := strings.TrimRight(s.Cfg.SupabaseURL, "/") + "/storage/v1/object/upload/sign/crop-photos/" + objectPath
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, signURL, bytes.NewReader([]byte(`{}`)))
		if err == nil {
			req.Header.Set("Authorization", "Bearer "+s.Cfg.SupabaseServiceRoleKey)
			req.Header.Set("apikey", s.Cfg.SupabaseServiceRoleKey)
			req.Header.Set("Content-Type", "application/json")
			httpResp, err := (&http.Client{Timeout: 6 * time.Second}).Do(req)
			if err == nil {
				defer httpResp.Body.Close()
				if httpResp.StatusCode >= 200 && httpResp.StatusCode < 300 {
					var signed struct {
						URL   string `json:"url"`
						Token string `json:"token"`
					}
					if err := json.NewDecoder(httpResp.Body).Decode(&signed); err == nil && signed.URL != "" {
						full := signed.URL
						if strings.HasPrefix(full, "/") {
							full = strings.TrimRight(s.Cfg.SupabaseURL, "/") + "/storage/v1" + full
						}
						resp["signed_url"] = full
						resp["token"] = signed.Token
						resp["upload_strategy"] = "supabase_signed_url"
					}
				}
			}
		}
	}
	return resp, nil
}

func (s *VisionService) Diagnose(ctx context.Context, userID, origName, cropHint, language string, raw []byte, fieldID *int) (*DiagnosisResult, error) {
	mimeType, ext, err := ValidateVisionImage(raw)
	if err != nil {
		return nil, err
	}

	resolvedCrop := strings.TrimSpace(cropHint)
	if fieldID != nil && *fieldID > 0 && s.Pool != nil {
		var dbCrop string
		err := s.Pool.QueryRow(ctx, `SELECT crop_type FROM fields WHERE id = $1 AND user_id = $2::uuid`, *fieldID, userID).Scan(&dbCrop)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrFieldNotOwned
		}
		if err != nil {
			return nil, err
		}
		if resolvedCrop == "" {
			resolvedCrop = dbCrop
		}
	}

	rawTmp, err := os.CreateTemp(s.StorageDir, "raw-*"+ext)
	if err != nil {
		return nil, err
	}
	rawPath := rawTmp.Name()
	if _, err := rawTmp.Write(raw); err != nil {
		_ = rawTmp.Close()
		_ = os.Remove(rawPath)
		return nil, err
	}
	_ = rawTmp.Close()
	defer os.Remove(rawPath)

	sanitizedName := newVisionUUID() + ext
	sanitizedPath := filepath.Join(s.StorageDir, sanitizedName)

	runCtx, cancel := context.WithTimeout(ctx, 18*time.Second)
	defer cancel()
	cmd := exec.CommandContext(runCtx, "python3", s.AnalyzerCmd, rawPath, sanitizedPath, resolvedCrop)
	outBytes, cmdErr := cmd.CombinedOutput()
	if cmdErr != nil {
		_ = os.Remove(sanitizedPath)
		return nil, fmt.Errorf("vision analyzer error: %v (%s)", cmdErr, strings.TrimSpace(string(outBytes)))
	}

	var parsed pyAnalyzeOutput
	if err := json.Unmarshal(outBytes, &parsed); err != nil {
		_ = os.Remove(sanitizedPath)
		return nil, fmt.Errorf("vision analyzer output parse error: %w", err)
	}
	if parsed.Error != "" {
		_ = os.Remove(sanitizedPath)
		return nil, fmt.Errorf("vision analyzer rejected file: %s", parsed.Error)
	}

	storagePath := "private-local/" + sanitizedName
	if sanitizedBytes, err := os.ReadFile(sanitizedPath); err == nil {
		if uploadedPath, upErr := s.tryUploadPrivateStorage(ctx, userID, sanitizedName, mimeType, sanitizedBytes); upErr == nil && uploadedPath != "" {
			storagePath = uploadedPath
			_ = os.Remove(sanitizedPath)
		}
	}

	// Ground confirmed symptoms against curated pathology RAG knowledge (never fabricate doses)
	citations := []KnowledgeCitation{}
	if !parsed.InsufficientEvidence && s.Knowledge != nil {
		qText := strings.TrimSpace(parsed.PrimaryIssue + " " + resolvedCrop + " disease pathology management")
		if hits, err := s.Knowledge.HybridSearch(ctx, KnowledgeQuery{
			Query:  qText,
			Crop:   resolvedCrop,
			Domain: "pathology",
			Limit:  3,
		}); err == nil && len(hits) > 0 {
			citations = hits
		} else if hits, err := s.Knowledge.HybridSearch(ctx, KnowledgeQuery{
			Query: qText,
			Crop:  resolvedCrop,
			Limit: 3,
		}); err == nil {
			citations = hits
		}
	}

	primaryIssue, advisory := localizeVisionAdvisory(language, parsed.PrimaryIssue, parsed.AdvisorySummary, parsed.InsufficientEvidence)

	res := &DiagnosisResult{
		UserID:               userID,
		FieldID:              fieldID,
		StoragePath:          storagePath,
		OriginalFilename:     filepath.Base(strings.TrimSpace(origName)),
		MimeType:             mimeType,
		FileBytes:            len(raw),
		WidthPx:              parsed.WidthPx,
		HeightPx:             parsed.HeightPx,
		BlurScore:            parsed.BlurScore,
		BrightnessScore:      parsed.BrightnessScore,
		QualityPassed:        parsed.QualityPassed,
		QualityIssues:        nonNilStrings(parsed.QualityIssues),
		DetectedCrop:         parsed.DetectedCrop,
		PrimaryIssue:         primaryIssue,
		Alternatives:         nonNilAlts(parsed.Alternatives),
		Confidence:           parsed.Confidence,
		Severity:             parsed.Severity,
		InsufficientEvidence: parsed.InsufficientEvidence,
		AdvisorySummary:      advisory,
		Citations:            citations,
		Telemetry:            parsed.Telemetry,
		CreatedAt:            time.Now().UTC(),
	}

	if s.Pool != nil {
		qiJSON, _ := json.Marshal(res.QualityIssues)
		altJSON, _ := json.Marshal(res.Alternatives)
		citJSON, _ := json.Marshal(res.Citations)
		err := s.Pool.QueryRow(ctx, `
			INSERT INTO diagnoses (
				user_id, field_id, storage_path, original_filename, mime_type, file_bytes,
				width_px, height_px, blur_score, brightness_score, quality_passed, quality_issues,
				detected_crop, primary_issue, alternatives, confidence, severity,
				insufficient_evidence, advisory_summary, citations
			) VALUES (
				$1::uuid, $2, $3, $4, $5, $6,
				$7, $8, $9, $10, $11, $12::jsonb,
				$13, $14, $15::jsonb, $16, $17,
				$18, $19, $20::jsonb
			)
			RETURNING id::text, created_at
		`,
			userID, fieldID, res.StoragePath, res.OriginalFilename, res.MimeType, res.FileBytes,
			res.WidthPx, res.HeightPx, res.BlurScore, res.BrightnessScore, res.QualityPassed, string(qiJSON),
			res.DetectedCrop, res.PrimaryIssue, string(altJSON), res.Confidence, res.Severity,
			res.InsufficientEvidence, res.AdvisorySummary, string(citJSON),
		).Scan(&res.ID, &res.CreatedAt)
		if err != nil {
			return nil, err
		}
	}
	return res, nil
}

func (s *VisionService) ListDiagnoses(ctx context.Context, userID string, fieldID *int, limit int) ([]DiagnosisResult, error) {
	if s.Pool == nil {
		return []DiagnosisResult{}, nil
	}
	if limit <= 0 || limit > 50 {
		limit = 20
	}
	query := `
		SELECT id::text, user_id::text, field_id, message_id::text, storage_path, original_filename,
		       mime_type, file_bytes, width_px, height_px, blur_score, brightness_score,
		       quality_passed, quality_issues, detected_crop, primary_issue, alternatives,
		       confidence, severity, insufficient_evidence, advisory_summary, citations, created_at
		FROM diagnoses
		WHERE user_id = $1::uuid`
	args := []any{userID}
	if fieldID != nil && *fieldID > 0 {
		query += ` AND field_id = $2 ORDER BY created_at DESC LIMIT $3`
		args = append(args, *fieldID, limit)
	} else {
		query += ` ORDER BY created_at DESC LIMIT $2`
		args = append(args, limit)
	}

	rows, err := s.Pool.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []DiagnosisResult{}
	for rows.Next() {
		var d DiagnosisResult
		var qiBytes, altBytes, citBytes []byte
		if err := rows.Scan(
			&d.ID, &d.UserID, &d.FieldID, &d.MessageID, &d.StoragePath, &d.OriginalFilename,
			&d.MimeType, &d.FileBytes, &d.WidthPx, &d.HeightPx, &d.BlurScore, &d.BrightnessScore,
			&d.QualityPassed, &qiBytes, &d.DetectedCrop, &d.PrimaryIssue, &altBytes,
			&d.Confidence, &d.Severity, &d.InsufficientEvidence, &d.AdvisorySummary, &citBytes, &d.CreatedAt,
		); err != nil {
			return nil, err
		}
		_ = json.Unmarshal(qiBytes, &d.QualityIssues)
		_ = json.Unmarshal(altBytes, &d.Alternatives)
		_ = json.Unmarshal(citBytes, &d.Citations)
		d.QualityIssues = nonNilStrings(d.QualityIssues)
		d.Alternatives = nonNilAlts(d.Alternatives)
		if d.Citations == nil {
			d.Citations = []KnowledgeCitation{}
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

func (s *VisionService) tryUploadPrivateStorage(ctx context.Context, userID, filename, mimeType string, body []byte) (string, error) {
	if s.Cfg == nil || strings.TrimSpace(s.Cfg.SupabaseURL) == "" || strings.TrimSpace(s.Cfg.SupabaseServiceRoleKey) == "" {
		return "", fmt.Errorf("supabase storage unconfigured")
	}
	objPath := userID + "/" + filename
	uploadURL := strings.TrimRight(s.Cfg.SupabaseURL, "/") + "/storage/v1/object/crop-photos/" + objPath
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, uploadURL, bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", "Bearer "+s.Cfg.SupabaseServiceRoleKey)
	req.Header.Set("apikey", s.Cfg.SupabaseServiceRoleKey)
	req.Header.Set("Content-Type", mimeType)
	req.Header.Set("x-upsert", "true")

	resp, err := (&http.Client{Timeout: 8 * time.Second}).Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, resp.Body)
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("storage HTTP %d", resp.StatusCode)
	}
	return "crop-photos/" + objPath, nil
}

func localizeVisionAdvisory(lang, primary, summary string, insufficient bool) (string, string) {
	switch strings.ToLower(strings.TrimSpace(lang)) {
	case "ta":
		if insufficient {
			return "போதிய தெளிவு இல்லை — தெளிவான புகைப்படம் தேவை",
				summary + "\nதெளிவான பகல் வெளிச்சத்தில் பாதிக்கப்பட்ட இலையை அருகில் இருந்து மீண்டும் படம் எடுத்து பதிவேற்றவும். உறுதிப்படுத்தாமல் பூச்சிக்கொல்லி தெளிக்க வேண்டாம்."
		}
		return primary, summary + "\nஅருகிலுள்ள வேளாண் அறிவியல் மையம் (KVK) அல்லது வேளாண் அதிகாரியிடம் உறுதிப்படுத்திய பிறகே மருந்து அளவைப் பயன்படுத்தவும்."
	case "hi":
		if insufficient {
			return "पर्याप्त स्पष्टता नहीं — साफ़ फ़ोटो दोबारा लें",
				summary + "\nकृपया दिन की रोशनी में पत्ती की साफ़ नज़दीकी तस्वीर लें।"
		}
		return primary, summary + "\nछिड़काव से पहले अपने स्थानीय KVK या कृषि विशेषज्ञ से पुष्टि अवश्य करें।"
	case "kn":
		if insufficient {
			return "ಸಾಕಷ್ಟು ಸ್ಪಷ್ಟತೆ ಇಲ್ಲ — ಸ್ಪಷ್ಟ ಫೋಟೋ ತೆಗೆಯಿರಿ",
				summary + "\nದಯವಿಟ್ಟು ಹಗಲಿನ ಬೆಳಕಿನಲ್ಲಿ ಎಲೆಯ ಹತ್ತಿರದ ಸ್ಪಷ್ಟ ಫೋಟೋ ಅಪ್‌ಲೋಡ್ ಮಾಡಿ."
		}
		return primary, summary + "\nಸಿಂಪಡಣೆ ಮಾಡುವ ಮೊದಲು ಹತ್ತಿರದ KVK ಅಥವಾ ಕೃಷಿ ತಜ್ಞರಿಂದ ದೃಢಪಡಿಸಿಕೊಳ್ಳಿ."
	default:
		return primary, summary
	}
}

func nonNilStrings(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

func nonNilAlts(a []DiagnosisAlternative) []DiagnosisAlternative {
	if a == nil {
		return []DiagnosisAlternative{}
	}
	return a
}
