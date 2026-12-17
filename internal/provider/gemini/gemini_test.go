package gemini

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/jin-ttao/resumer/internal/session"
)

func fixtureDir(t *testing.T) string {
	t.Helper()
	_, thisFile, _, _ := runtime.Caller(0)
	root := filepath.Join(filepath.Dir(thisFile), "..", "..", "..", "tests", "fixtures", "gemini")
	abs, err := filepath.Abs(root)
	if err != nil {
		t.Fatal(err)
	}
	return abs
}

func withoutDateFilters(f session.Filters) session.Filters {
	f.AllTime = true
	f.Days = -1
	return f
}

func listAll(t *testing.T) map[string]session.Session {
	t.Helper()
	t.Setenv(envSessionRoot, fixtureDir(t))
	sessions, err := New().ListSessions(withoutDateFilters(session.Filters{}))
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]session.Session{}
	for _, s := range sessions {
		out[s.SessionID] = s
	}
	return out
}

func TestFixtureParsing(t *testing.T) {
	sessions := listAll(t)
	if len(sessions) != 3 {
		t.Fatalf("expected 3 gemini sessions, got %d", len(sessions))
	}

	one := sessions["11111111-1111-4111-8111-111111111111"]
	if one.Source != "gemini" {
		t.Errorf("source = %q", one.Source)
	}
	if one.ProjectLabel != "gemini-one" || one.Cwd != "/tmp/resumer-fixtures/gemini-one" {
		t.Errorf("project/cwd = %q / %q", one.ProjectLabel, one.Cwd)
	}
	if one.FirstTS != "2026-04-15T01:00:00.000Z" || one.LastTS != "2026-04-15T01:05:30.000Z" {
		t.Errorf("timestamps = %q .. %q", one.FirstTS, one.LastTS)
	}
	if len(one.Prompts) != 2 ||
		one.FirstPrompt != "fixture one first prompt" ||
		one.LastPrompt != "fixture one second prompt" {
		t.Errorf("prompts = %+v", one.Prompts)
	}
	if one.AsstCount != 2 {
		t.Errorf("assistant count = %d, want 2", one.AsstCount)
	}
	if one.Tokens == nil {
		t.Fatal("token usage missing from gemini message records")
	}
	if one.Tokens.Input != 300 || one.Tokens.Output != 90 || one.Tokens.CacheRead != 50 ||
		one.Tokens.CacheCreate != 20 || one.Tokens.Turns != 2 {
		t.Errorf("tokens = %+v", *one.Tokens)
	}
	wantArgv := []string{"gemini", "--resume", one.SessionID}
	if strings.Join(one.ResumeArgv, " ") != strings.Join(wantArgv, " ") {
		t.Errorf("resume argv = %v, want %v", one.ResumeArgv, wantArgv)
	}

	legacy := sessions["22222222-2222-4222-8222-222222222222"]
	if !strings.HasSuffix(legacy.Path, ".json") {
		t.Errorf("legacy session path = %q", legacy.Path)
	}
	if legacy.ProjectLabel != "gemini-two" ||
		legacy.FirstPrompt != "legacy fixture prompt" ||
		legacy.AsstCount != 1 {
		t.Errorf("legacy session = %+v", legacy)
	}

	// A fixture with no user turns and a system notice must not invent a
	// prompt or count info records as assistant messages.
	quiet := sessions["33333333-3333-4333-8333-333333333333"]
	if len(quiet.Prompts) != 0 || quiet.FirstPrompt != "" || quiet.AsstCount != 0 {
		t.Errorf("quiet session prompts = %+v, assistant = %d", quiet.Prompts, quiet.AsstCount)
	}
}

func TestProjectFilter(t *testing.T) {
	t.Setenv(envSessionRoot, fixtureDir(t))
	p := New()
	got, err := p.ListSessions(session.Filters{
		AllTime: true, Days: -1, Project: "GEMINI-ONE",
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("project filter = %+v", got)
	}
	for _, s := range got {
		if s.ProjectLabel != "gemini-one" {
			t.Errorf("project filter leaked %q", s.ProjectLabel)
		}
	}
}

func TestDateFilter(t *testing.T) {
	t.Setenv(envSessionRoot, fixtureDir(t))
	p := New()
	on, err := p.ListSessions(session.Filters{Date: "2026-04-15", Days: -1})
	if err != nil {
		t.Fatal(err)
	}
	if len(on) != 3 {
		t.Errorf("date filter on fixture day: got %d, want 3", len(on))
	}
	off, err := p.ListSessions(session.Filters{Date: "2020-01-01", Days: -1})
	if err != nil {
		t.Fatal(err)
	}
	if len(off) != 0 {
		t.Errorf("date filter off-day: got %d, want 0", len(off))
	}
}

func TestDaysFilter(t *testing.T) {
	t.Setenv(envSessionRoot, fixtureDir(t))
	p := New()

	// All fixture recordings are historical; a 3-day default window must
	// exclude them, while --all includes them.
	recent, err := p.ListSessions(session.Filters{Days: -1})
	if err != nil {
		t.Fatal(err)
	}
	if len(recent) != 0 {
		t.Errorf("days filter: got %d old sessions, want 0", len(recent))
	}
	all, err := p.ListSessions(withoutDateFilters(session.Filters{}))
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 3 {
		t.Errorf("all-time filter: got %d, want 3", len(all))
	}

	// A session active today must survive the same window; a session whose
	// lastUpdated was a month ago must not.
	tmp := t.TempDir()
	today := time.Now().UTC()
	datePrefix := today.Format("2006-01-02")
	stamp := today.Format("2006-01-02T15-04-05")
	freshTS := todayISO()
	writeSessionFile(t, tmp, "session-"+datePrefix+"T01-00-11111111.jsonl",
		sessionLine("11111111-1111-4111-8111-111111111111", "2026-04-15T01:00:00.000Z", "2026-04-15T01:05:00.000Z")+
			messageLine("u1", "user", "2026-04-15T01:01:00.000Z", `[{"text":"old"}]`)+
			metadataSetLine(`{"lastUpdated":"`+freshTS+`"}`))
	writeSessionFile(t, tmp, "session-"+stamp+"-22222222.jsonl",
		sessionLine("22222222-2222-4222-8222-222222222222", "2026-04-15T02:00:00.000Z", "2026-04-15T02:05:00.000Z")+
			messageLine("u2", "user", "2026-04-15T02:01:00.000Z", `[{"text":"stale"}]`))
	t.Setenv(envSessionRoot, tmp)
	got, err := p.ListSessions(session.Filters{Days: -1})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].SessionID != "11111111-1111-4111-8111-111111111111" {
		t.Fatalf("days filter with fresh session = %+v", got)
	}
	if got[0].LastTS != freshTS {
		t.Errorf("metadata $set.lastUpdated not applied: %q", got[0].LastTS)
	}
}

func TestLoadDetail(t *testing.T) {
	t.Setenv(envSessionRoot, fixtureDir(t))
	p := New()
	got, err := p.LoadDetail("11111111-1111-4111-8111-111111111111")
	if err != nil {
		t.Fatal(err)
	}
	if got == nil || got.FirstPrompt != "fixture one first prompt" {
		t.Fatalf("LoadDetail = %+v", got)
	}
	missing, err := p.LoadDetail("does-not-exist")
	if err != nil {
		t.Fatal(err)
	}
	if missing != nil {
		t.Errorf("missing id should return nil, got %+v", missing)
	}
}

func TestCurrentJSONLMutations(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "session-2026-04-15T03-00-aaaaaaaa.jsonl")
	content := sessionLine("aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa", "2026-04-15T03:00:00.000Z", "2026-04-15T03:10:00.000Z") +
		messageLine("u1", "user", "2026-04-15T03:01:00.000Z", `[{"text":"before patch"}]`) +
		messageLine("u2", "user", "2026-04-15T03:02:00.000Z", `[{"text":"drop me"}]`) +
		metadataSetLine(`{"sessionId":"aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa","lastUpdated":"2026-04-15T03:10:00.000Z","directories":["/tmp/renamed-project"]}`) +
		messageLine("u3", "user", "2026-04-15T03:03:00.000Z", `[{"text":"keep me"}]`) +
		"{\"$patch\":{\"updates\":[{\"id\":\"u1\",\"content\":\"after patch\"}],\"removeIds\":[\"u2\"]}}\n" +
		"{\"$rewindTo\":\"u3\"}\n"
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}

	got := New().parseJSONL(path)
	if got == nil {
		t.Fatal("parseJSONL returned nil")
	}
	if len(got.Prompts) != 1 || got.FirstPrompt != "after patch" {
		t.Fatalf("patches/rewind not applied: prompts = %+v", got.Prompts)
	}
	if got.ProjectLabel != "renamed-project" || got.Cwd != "/tmp/renamed-project" {
		t.Errorf("directories metadata not applied: %q / %q", got.ProjectLabel, got.Cwd)
	}
}

func TestExtractText(t *testing.T) {
	cases := []struct{ name, raw, want string }{
		{"string", `"hello"`, "hello"},
		{"array", `[{"text":"a"},{"text":"b"}]`, "ab"},
		{"function call", `[{"functionCall":{"name":"read_file","args":{}}}]`, "[functionCall: read_file]"},
		{"inline data", `[{"inlineData":{"mimeType":"image/png","data":"x"}}]`, "[inlineData]"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := extractText([]byte(c.raw)); got != c.want {
				t.Errorf("extractText = %q, want %q", got, c.want)
			}
		})
	}
}

func sessionLine(id, start, last string) string {
	return `{"sessionId":"` + id + `","projectHash":"hash","startTime":"` + start +
		`","lastUpdated":"` + last + `","kind":"main"}` + "\n"
}

func messageLine(id, typ, ts, content string) string {
	return `{"id":"` + id + `","timestamp":"` + ts + `","type":"` + typ +
		`","content":` + content + `}` + "\n"
}

func metadataSetLine(set string) string {
	return "{\"$set\":" + set + "}\n"
}

func writeSessionFile(t *testing.T, dir, name, content string) string {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func todayISO() string {
	return time.Now().UTC().Format("2006-01-02T15:04:05.000Z")
}
