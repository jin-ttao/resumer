package render

import (
	"strings"
	"testing"

	"github.com/jin-ttao/resumer/internal/session"
)

func TestFullBoxCapsOpeningAndRecentPromptPreviews(t *testing.T) {
	long := strings.Repeat("x", PromptPreviewWidth+20)
	s := &session.Session{Prompts: []session.Prompt{
		{Text: long},
		{Text: long},
		{Text: long},
		{Text: long},
	}}

	box := FullBox(s)
	preview := strings.Repeat("x", PromptPreviewWidth-1) + "…"
	if got := strings.Count(box, preview); got != 4 {
		t.Fatalf("FullBox() contains %d capped prompt previews, want 4:\n%s", got, box)
	}
	if strings.Contains(box, long) {
		t.Fatal("FullBox() rendered a full long prompt")
	}
}
