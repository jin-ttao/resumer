package render

import (
	"strings"
	"testing"

	"github.com/jin-ttao/resumer/internal/session"
	"github.com/jin-ttao/resumer/internal/textutil"
)

func TestWideBoxRendersThreeColumnsWithinRequestedWidth(t *testing.T) {
	s := &session.Session{
		Source: "claude-code", ProjectLabel: "resumer", SessionID: "session-id",
		Prompts: []session.Prompt{{Text: "opening request"}, {Text: "middle prompt"}, {Text: "middle prompt 2"}, {Text: "recent request"}},
	}
	const width = 180
	got := WideBox(s, width)
	for _, heading := range []string{"metadata", "opening prompts", "recent prompts"} {
		if !strings.Contains(got, heading) {
			t.Errorf("WideBox() missing %q column", heading)
		}
	}
	for _, line := range strings.Split(got, "\n") {
		if displayWidth := textutil.DisplayWidth(line); displayWidth != width {
			t.Errorf("WideBox() line width = %d, want %d: %q", displayWidth, width, line)
		}
	}
}

func TestWideBoxFallsBackBelowMinimumWidth(t *testing.T) {
	s := &session.Session{ProjectLabel: "narrow"}
	if got, want := WideBox(s, 89), FullBox(s); got != want {
		t.Fatalf("WideBox() narrow fallback differs from FullBox()")
	}
}
