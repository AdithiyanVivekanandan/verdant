package voice

import (
	"context"
	"sort"
	"sync"
	"time"
)

type ProviderCapabilities struct {
	NativeSpeechToSpeech bool     `json:"native_speech_to_speech"`
	SupportsBargeIn      bool     `json:"supports_barge_in"`
	SupportsAsyncTools   bool     `json:"supports_async_tools"`
	SupportedLanguages   []string `json:"supported_languages"`
	Transport            string   `json:"transport"`
}

type TurnLatency struct {
	TurnID        string `json:"turn_id"`
	MicToServerMs int64  `json:"mic_to_server_ms"`
	EOUDelayMs    int64  `json:"eou_delay_ms"`
	ToolExecMs    int64  `json:"tool_exec_ms"`
	FirstAudioMs  int64  `json:"first_audio_ms"`
	TotalTurnMs   int64  `json:"total_turn_ms"`
	Interrupted   bool   `json:"interrupted"`
	Provider      string `json:"provider"`
	Timestamp     string `json:"timestamp"`
}

type LatencySummary struct {
	SampleCount      int           `json:"sample_count"`
	P50FirstAudioMs  int64         `json:"p50_first_audio_ms"`
	P95FirstAudioMs  int64         `json:"p95_first_audio_ms"`
	P50TotalTurnMs   int64         `json:"p50_total_turn_ms"`
	P95TotalTurnMs   int64         `json:"p95_total_turn_ms"`
	RecentTurns      []TurnLatency `json:"recent_turns"`
}

type MetricsStore struct {
	mu    sync.Mutex
	turns []TurnLatency
}

func NewMetricsStore() *MetricsStore {
	return &MetricsStore{turns: make([]TurnLatency, 0, 100)}
}

func (m *MetricsStore) Record(t TurnLatency) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.turns = append(m.turns, t)
	if len(m.turns) > 200 {
		m.turns = m.turns[len(m.turns)-200:]
	}
}

func (m *MetricsStore) Summary() LatencySummary {
	m.mu.Lock()
	defer m.mu.Unlock()

	if len(m.turns) == 0 {
		return LatencySummary{RecentTurns: []TurnLatency{}}
	}
	first := make([]int64, 0, len(m.turns))
	total := make([]int64, 0, len(m.turns))
	for _, t := range m.turns {
		if t.FirstAudioMs > 0 {
			first = append(first, t.FirstAudioMs)
		}
		if t.TotalTurnMs > 0 {
			total = append(total, t.TotalTurnMs)
		}
	}
	recentCount := 10
	if len(m.turns) < recentCount {
		recentCount = len(m.turns)
	}
	recent := append([]TurnLatency(nil), m.turns[len(m.turns)-recentCount:]...)
	return LatencySummary{
		SampleCount:     len(m.turns),
		P50FirstAudioMs: percentile(first, 50),
		P95FirstAudioMs: percentile(first, 95),
		P50TotalTurnMs:  percentile(total, 50),
		P95TotalTurnMs:  percentile(total, 95),
		RecentTurns:     recent,
	}
}

func percentile(vals []int64, p int) int64 {
	if len(vals) == 0 {
		return 0
	}
	cp := append([]int64(nil), vals...)
	sort.Slice(cp, func(i, j int) bool { return cp[i] < cp[j] })
	idx := (len(cp) - 1) * p / 100
	return cp[idx]
}

type VoiceSession struct {
	SessionID      string
	UserID         string
	FarmerName     string
	Language       string
	Provider       string
	CreatedAt      time.Time
	ExpiresAt      time.Time
	LastActivityAt time.Time

	mu           sync.Mutex
	activeCancel context.CancelFunc
	activeTurnID string
}

func (s *VoiceSession) SetActiveTurn(turnID string, cancel context.CancelFunc) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.activeCancel != nil {
		s.activeCancel()
	}
	s.activeTurnID = turnID
	s.activeCancel = cancel
}

func (s *VoiceSession) CancelActiveTurn() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	id := s.activeTurnID
	if s.activeCancel != nil {
		s.activeCancel()
		s.activeCancel = nil
	}
	s.activeTurnID = ""
	return id
}
