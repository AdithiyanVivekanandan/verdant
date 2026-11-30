package ratelimit

import (
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gofiber/fiber/v2"
)

type Rule struct {
	requests int
	window   time.Duration
}

type prefixRule struct {
	prefix string
	rule   Rule
}

// Middleware is a sliding-window in-memory limiter supporting exact path rules and
// trailing-slash prefix rules (e.g. "/api/v1/copilot/"), with periodic bucket pruning.
func Middleware(defaultLimit int, defaultWindow time.Duration, pathLimits map[string]Rule) fiber.Handler {
	buckets := make(map[string][]time.Time)
	var mu sync.Mutex
	var lastPrune = time.Now()

	exact := make(map[string]Rule)
	var prefixes []prefixRule
	for path, value := range pathLimits {
		if strings.HasSuffix(path, "/") {
			prefixes = append(prefixes, prefixRule{prefix: path, rule: value})
		} else {
			exact[path] = value
		}
	}
	sort.Slice(prefixes, func(i, j int) bool {
		return len(prefixes[i].prefix) > len(prefixes[j].prefix)
	})

	resolveRule := func(path string) Rule {
		if r, ok := exact[path]; ok {
			return r
		}
		for _, pr := range prefixes {
			if strings.HasPrefix(path, pr.prefix) || path == strings.TrimSuffix(pr.prefix, "/") {
				return pr.rule
			}
		}
		return Rule{requests: defaultLimit, window: defaultWindow}
	}

	return func(c *fiber.Ctx) error {
		path := c.Path()
		rule := resolveRule(path)

		key := c.IP() + ":" + path
		now := time.Now()
		cutoff := now.Add(-rule.window)

		mu.Lock()
		if now.Sub(lastPrune) > 5*time.Minute && len(buckets) > 256 {
			staleCutoff := now.Add(-15 * time.Minute)
			for k, ts := range buckets {
				if len(ts) == 0 || ts[len(ts)-1].Before(staleCutoff) {
					delete(buckets, k)
				}
			}
			lastPrune = now
		}

		recent := buckets[key]
		kept := recent[:0]
		for _, at := range recent {
			if at.After(cutoff) {
				kept = append(kept, at)
			}
		}
		if len(kept) >= rule.requests {
			buckets[key] = kept
			mu.Unlock()
			c.Set("Retry-After", strconv.Itoa(int(rule.window.Seconds())))
			return c.Status(fiber.StatusTooManyRequests).JSON(fiber.Map{
				"detail": "Rate limit exceeded. Try again later.",
			})
		}
		buckets[key] = append(kept, now)
		mu.Unlock()

		return c.Next()
	}
}

// PathLimit builds the path override map entry.
func PathLimit(requests int, window time.Duration) Rule {
	return Rule{requests: requests, window: window}
}
