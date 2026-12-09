package tui

import (
	"bytes"
	"strings"
	"testing"

	"github.com/charmbracelet/bubbles/list"
	"github.com/jin-ttao/resumer/internal/session"
)

func TestRowDelegateUsesTwoSpacesBetweenColumns(t *testing.T) {
	item := sessionItem{s: session.Session{
		Source:       "claude-code",
		ProjectLabel: "project",
		FirstPrompt:  "prompt",
	}}
	model := list.New([]list.Item{item}, rowDelegate{}, 180, 5)
	var out bytes.Buffer
	(rowDelegate{}).Render(&out, model, 0, item)

	row := out.String()
	badgeEnd := strings.Index(row, "[cc]") + len("[cc]")
	projectStart := strings.Index(row, "project")
	if badgeEnd < len("[cc]") || projectStart <= badgeEnd {
		t.Fatalf("could not locate badge and project columns in %q", row)
	}
	if got := row[badgeEnd:projectStart]; !strings.Contains(got, "  ") {
		t.Fatalf("badge/project columns should have two-space separation, got %q", got)
	}
}
