package render

import (
	"strings"
	"testing"

	"github.com/jin-ttao/resumer/internal/session"
)

func TestCacheHitPercentUsesAllInputCategories(t *testing.T) {
	tokens := &session.TokenUsage{Input: 100, CacheRead: 800, CacheCreate: 100, Turns: 1}
	if got := cacheHitPercent(tokens); got != "80%" {
		t.Fatalf("cacheHitPercent() = %q, want 80%%", got)
	}

	box := FullBox(&session.Session{Tokens: tokens})
	if !strings.Contains(box, "(cache hit 80%)") {
		t.Fatalf("FullBox() did not render corrected cache hit percentage:\n%s", box)
	}
}

func TestCacheHitPercentHandlesInvalidTotals(t *testing.T) {
	tests := []struct {
		name   string
		tokens *session.TokenUsage
	}{
		{name: "nil"},
		{name: "zero total", tokens: &session.TokenUsage{}},
		{name: "negative input", tokens: &session.TokenUsage{Input: -1, CacheRead: 1}},
		{name: "negative cache read", tokens: &session.TokenUsage{Input: 1, CacheRead: -1}},
		{name: "negative cache creation", tokens: &session.TokenUsage{Input: 1, CacheCreate: -1}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := cacheHitPercent(tt.tokens); got != "--" {
				t.Fatalf("cacheHitPercent() = %q, want --", got)
			}
		})
	}
}
