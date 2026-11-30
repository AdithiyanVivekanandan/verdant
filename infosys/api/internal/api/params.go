package api

import (
	"encoding/json"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gofiber/fiber/v2"
)

var timeLayouts = []string{
	time.RFC3339Nano,
	time.RFC3339,
	"2006-01-02T15:04:05.999999999",
	"2006-01-02T15:04:05",
	"2006-01-02T15:04",
	"2006-01-02",
}

// parseTime accepts the ISO-8601 forms the Python API accepts. Layouts without
// a zone are interpreted as UTC.
func parseTime(value string) (time.Time, error) {
	value = strings.TrimSpace(value)
	for _, layout := range timeLayouts {
		if parsed, err := time.Parse(layout, value); err == nil {
			if parsed.Location() == time.UTC || layout == time.RFC3339 || layout == time.RFC3339Nano {
				return parsed.UTC(), nil
			}
			return time.Date(parsed.Year(), parsed.Month(), parsed.Day(), parsed.Hour(), parsed.Minute(),
				parsed.Second(), parsed.Nanosecond(), time.UTC), nil
		}
	}
	return time.Time{}, fiber.NewError(fiber.StatusUnprocessableEntity, "Invalid date")
}

func queryInt(c *fiber.Ctx, key string, fallback int) (int, error) {
	raw := c.Query(key)
	if raw == "" {
		return fallback, nil
	}
	value, err := strconv.Atoi(raw)
	if err != nil {
		return 0, fiber.NewError(fiber.StatusUnprocessableEntity, "Invalid integer query parameter")
	}
	return value, nil
}

func queryTime(c *fiber.Ctx, key string) (*time.Time, error) {
	raw := c.Query(key)
	if raw == "" {
		return nil, nil
	}
	parsed, err := parseTime(raw)
	if err != nil {
		return nil, fiber.NewError(fiber.StatusUnprocessableEntity, "Invalid date")
	}
	return &parsed, nil
}

// present reports whether a JSON key was supplied and is not null.
func present(body map[string]json.RawMessage, key string) (json.RawMessage, bool) {
	raw, ok := body[key]
	if !ok || strings.TrimSpace(string(raw)) == "null" {
		return nil, false
	}
	return raw, true
}

func stringField(body map[string]json.RawMessage, key string, min, max int) (*string, bool, error) {
	raw, ok := present(body, key)
	if !ok {
		if _, exists := body[key]; exists {
			return nil, true, nil
		}
		return nil, false, nil
	}
	var value string
	if err := json.Unmarshal(raw, &value); err != nil {
		return nil, true, fiber.NewError(fiber.StatusUnprocessableEntity, "Invalid "+key)
	}
	length := utf8.RuneCountInString(value)
	if length < min || (max > 0 && length > max) {
		return nil, true, fiber.NewError(fiber.StatusUnprocessableEntity, "Invalid "+key)
	}
	return &value, true, nil
}

func floatField(body map[string]json.RawMessage, key string) (*float64, bool, error) {
	raw, ok := present(body, key)
	if !ok {
		if _, exists := body[key]; exists {
			return nil, true, nil
		}
		return nil, false, nil
	}
	var value float64
	if err := json.Unmarshal(raw, &value); err != nil {
		return nil, true, fiber.NewError(fiber.StatusUnprocessableEntity, "Invalid "+key)
	}
	return &value, true, nil
}

func timeField(body map[string]json.RawMessage, key string) (*time.Time, bool, error) {
	raw, ok := present(body, key)
	if !ok {
		if _, exists := body[key]; exists {
			return nil, true, nil
		}
		return nil, false, nil
	}
	var value string
	if err := json.Unmarshal(raw, &value); err != nil {
		return nil, true, fiber.NewError(fiber.StatusUnprocessableEntity, "Invalid "+key)
	}
	parsed, err := parseTime(value)
	if err != nil {
		return nil, true, fiber.NewError(fiber.StatusUnprocessableEntity, "Invalid "+key)
	}
	return &parsed, true, nil
}
