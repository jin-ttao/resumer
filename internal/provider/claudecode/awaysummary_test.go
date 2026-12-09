package claudecode

import (
	"os"
	"path/filepath"
	"testing"
)

func TestParseJSONLUsesLatestAwaySummary(t *testing.T) {
	path := filepath.Join(t.TempDir(), "session.jsonl")
	data := "" +
		`{"type":"system","subtype":"away_summary","content":"  first recap  "}` + "\n" +
		`{"type":"system","subtype":"away_summary","content":" latest recap "}` + "\n"
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}

	s := New().parseJSONL(path)
	if s == nil {
		t.Fatal("parseJSONL() returned nil")
	}
	if got, want := s.Subtitle, "summary: latest recap"; got != want {
		t.Fatalf("Subtitle = %q, want %q", got, want)
	}
}

func TestParseJSONLIgnoresEmptyAwaySummary(t *testing.T) {
	path := filepath.Join(t.TempDir(), "session.jsonl")
	data := `{"type":"system","subtype":"away_summary","content":"  "}` + "\n"
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}

	s := New().parseJSONL(path)
	if s == nil {
		t.Fatal("parseJSONL() returned nil")
	}
	if s.Subtitle != "" {
		t.Fatalf("Subtitle = %q, want empty", s.Subtitle)
	}
}
