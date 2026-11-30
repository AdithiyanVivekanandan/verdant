package services

import (
	"strings"
	"time"

	"verdant/api/internal/pyfmt"
)

// PyRound rounds like Python's round(value, digits).
func PyRound(value float64, digits int) float64 { return pyfmt.Round(value, digits) }

// PyIso formats a timestamp like Python's datetime.isoformat().
func PyIso(t time.Time) string { return pyfmt.Iso(t) }

func normaliseKey(value string) string {
	return strings.ToLower(strings.TrimSpace(value))
}
