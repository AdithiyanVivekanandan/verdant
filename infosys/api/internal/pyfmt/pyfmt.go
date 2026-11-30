// Package pyfmt reproduces the JSON-facing formatting of the Python API.
package pyfmt

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
)

// Round matches Python's round(value, digits) for the values this API emits.
func Round(value float64, digits int) float64 {
	if math.IsNaN(value) || math.IsInf(value, 0) {
		return value
	}
	parsed, err := strconv.ParseFloat(strconv.FormatFloat(value, 'f', digits, 64), 64)
	if err != nil {
		return value
	}
	return parsed
}

// Iso formats a timestamp like datetime.isoformat(): a +00:00 offset and
// microseconds only when non-zero.
func Iso(t time.Time) string {
	t = t.UTC()
	out := t.Format("2006-01-02T15:04:05")
	if micro := t.Nanosecond() / 1000; micro != 0 {
		out += "." + strings.TrimRight(fmt.Sprintf("%06d", micro), "0")
	}
	return out + "+00:00"
}
