// Package gemini parses Gemini CLI chat recordings under
// ~/.gemini/tmp/*/chats.
//
// Current Gemini CLI versions write one JSONL file per session. The first
// line is a SessionMetadataRecord (sessionId, projectHash, startTime,
// lastUpdated, kind, directories); later lines are message records or
// metadata patches. Older versions wrote the same fields as a single JSON
// object with a top-level messages array. Both shapes are supported.
package gemini

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/jin-ttao/resumer/internal/session"
	"github.com/jin-ttao/resumer/internal/textutil"
)

const (
	envSessionRoot = "RESUMER_GEMINI_SESSION_ROOT"
	envGeminiBin   = "RESUMER_GEMINI_BIN"
	maxLineBytes   = 10 << 20
)

func sessionRoot() string {
	if v := os.Getenv(envSessionRoot); v != "" {
		return v
	}
	home := os.Getenv("GEMINI_CLI_HOME")
	if home == "" {
		var err error
		home, err = os.UserHomeDir()
		if err != nil {
			home = ""
		}
	}
	return filepath.Join(home, ".gemini", "tmp")
}

func geminiBin() string {
	bin := os.Getenv(envGeminiBin)
	if bin == "" {
		bin = "gemini"
	}
	return bin
}

func geminiBinAvailable() bool {
	_, err := exec.LookPath(geminiBin())
	return err == nil
}

// Provider implements provider.Provider for Gemini CLI.
type Provider struct{}

func New() *Provider { return &Provider{} }

func (p *Provider) Name() string      { return "gemini" }
func (p *Provider) Badge() string     { return "gemini" }
func (p *Provider) BadgeANSI() string { return "\x1b[35m" } // magenta

func (p *Provider) IsAvailable() bool {
	// Gemini has no global session index: a user can have recordings even
	// when the binary is not on PATH (e.g. invoked from another shell).
	st, err := os.Stat(sessionRoot())
	return err == nil && st.IsDir()
}

// geminiRecord covers both the metadata line and message lines of a JSONL
// recording. RawSet/RawPatch are kept raw because their payloads differ by
// record type.
type geminiRecord struct {
	ID           string          `json:"id"`
	SessionID    string          `json:"sessionId"`
	ProjectHash  string          `json:"projectHash"`
	StartTime    string          `json:"startTime"`
	LastUpdated  string          `json:"lastUpdated"`
	Kind         string          `json:"kind"`
	Directories  []string        `json:"directories"`
	Timestamp    string          `json:"timestamp"`
	Type         string          `json:"type"`
	Content      json.RawMessage `json:"content"`
	ToolCalls    json.RawMessage `json:"toolCalls"`
	Thoughts     json.RawMessage `json:"thoughts"`
	Tokens       *geminiTokens   `json:"tokens"`
	Messages     json.RawMessage `json:"messages"`
	RawSet       json.RawMessage `json:"$set"`
	RawPatch     json.RawMessage `json:"$patch"`
	RawRewindTo  string          `json:"$rewindTo"`
}

type geminiTokens struct {
	Input   int64 `json:"input"`
	Output  int64 `json:"output"`
	Cached  int64 `json:"cached"`
	Thought int64 `json:"thoughts"`
	Tool    int64 `json:"tool"`
	Total   int64 `json:"total"`
}

type metadataPatch struct {
	SessionID   string   `json:"sessionId"`
	StartTime   string   `json:"startTime"`
	LastUpdated string   `json:"lastUpdated"`
	Kind        string   `json:"kind"`
	Directories []string `json:"directories"`
}

type messagePatch struct {
	ID        string          `json:"id"`
	Content   json.RawMessage `json:"content"`
	ToolCalls json.RawMessage `json:"toolCalls"`
}

type messagePatchRecord struct {
	ID       string          `json:"id"`
	Content  json.RawMessage `json:"content"`
	ToolCall json.RawMessage `json:"toolCalls"`
	Updates  []messagePatch  `json:"updates"`
	RemoveID []string        `json:"removeIds"`
	OrderIDs []string        `json:"orderIds"`
}

// sessionMessages is the accumulator shared by JSONL and legacy JSON
// parsing. Later records patch earlier ones, mirroring Gemini CLI's reader.
type sessionMessages struct {
	sessionID   string
	projectHash string
	firstTS     string
	lastTS      string
	kind        string
	dirs        []string
	order       []string
	messages    map[string]*geminiRecord
	tokens      session.TokenUsage
}

func newSessionMessages() *sessionMessages {
	return &sessionMessages{messages: map[string]*geminiRecord{}}
}

func (sm *sessionMessages) setMetadata(r geminiRecord) {
	if r.SessionID != "" {
		sm.sessionID = r.SessionID
	}
	if r.ProjectHash != "" {
		sm.projectHash = r.ProjectHash
	}
	if r.StartTime != "" {
		sm.firstTS = r.StartTime
	}
	if r.LastUpdated != "" {
		sm.lastTS = r.LastUpdated
	}
	if r.Kind != "" {
		sm.kind = r.Kind
	}
	if len(r.Directories) > 0 {
		sm.dirs = append([]string(nil), r.Directories...)
	}
}

func (sm *sessionMessages) addMessage(r geminiRecord) {
	if r.ID == "" {
		return
	}
	if _, ok := sm.messages[r.ID]; !ok {
		sm.order = append(sm.order, r.ID)
	}
	msg := r
	sm.messages[r.ID] = &msg
	if r.Timestamp != "" {
		if sm.firstTS == "" {
			sm.firstTS = r.Timestamp
		}
		sm.lastTS = r.Timestamp
	}
}

func applyMessagePatch(dst *geminiRecord, patch messagePatch) {
	if patch.Content != nil {
		dst.Content = patch.Content
	}
	if patch.ToolCalls != nil {
		dst.ToolCalls = patch.ToolCalls
	}
}

func (sm *sessionMessages) patchMessage(pr messagePatchRecord) {
	patches := []messagePatch{}
	if pr.ID != "" {
		patches = append(patches, messagePatch{
			ID: pr.ID, Content: pr.Content, ToolCalls: pr.ToolCall,
		})
	}
	patches = append(patches, pr.Updates...)
	for _, p := range patches {
		if dst, ok := sm.messages[p.ID]; ok {
			applyMessagePatch(dst, p)
		}
	}
	removed := map[string]bool{}
	for _, id := range pr.RemoveID {
		removed[id] = true
	}
	if len(removed) > 0 {
		for id := range removed {
			delete(sm.messages, id)
		}
		kept := sm.order[:0]
		for _, id := range sm.order {
			if !removed[id] {
				kept = append(kept, id)
			}
		}
		sm.order = kept
	}
	if len(pr.OrderIDs) > 0 {
		ordered := map[string]bool{}
		var head []string
		var body []string
		for _, id := range pr.OrderIDs {
			if _, ok := sm.messages[id]; ok && !ordered[id] {
				head = append(head, id)
				ordered[id] = true
			}
		}
		for _, id := range sm.order {
			if !ordered[id] {
				body = append(body, id)
			}
		}
		sm.order = append(head, body...)
	}
}

func (sm *sessionMessages) rewind(id string) {
	for i, msgID := range sm.order {
		if msgID == id {
			// Gemini CLI's $rewindTo discards the target message and
			// everything after it.
			for _, drop := range sm.order[i:] {
				delete(sm.messages, drop)
			}
			sm.order = sm.order[:i]
			return
		}
	}
}

func (sm *sessionMessages) applyMetadataSet(raw json.RawMessage) {
	var patch metadataPatch
	if err := json.Unmarshal(raw, &patch); err != nil {
		return
	}
	sm.setMetadata(geminiRecord{
		SessionID: patch.SessionID, StartTime: patch.StartTime,
		LastUpdated: patch.LastUpdated, Kind: patch.Kind,
		Directories: patch.Directories,
	})
	var messages struct {
		Messages []geminiRecord `json:"messages"`
	}
	if err := json.Unmarshal(raw, &messages); err == nil && len(messages.Messages) > 0 {
		sm.messages = map[string]*geminiRecord{}
		sm.order = nil
		for _, msg := range messages.Messages {
			sm.addMessage(msg)
		}
	}
}

// parseJSONL reads a current-format session recording. Returns nil when the
// file has no sessionId (or cannot be read).
func (p *Provider) parseJSONL(path string) *session.Session {
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()

	sm := newSessionMessages()
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 64<<10), maxLineBytes)
	for sc.Scan() {
		line := bytes.TrimSpace(sc.Bytes())
		if len(line) == 0 {
			continue
		}
		var r geminiRecord
		if err := json.Unmarshal(line, &r); err != nil {
			continue
		}
		switch {
		case r.RawRewindTo != "":
			sm.rewind(r.RawRewindTo)
		case len(r.RawPatch) > 0:
			var pr messagePatchRecord
			if err := json.Unmarshal(r.RawPatch, &pr); err == nil {
				sm.patchMessage(pr)
			}
		case len(r.RawSet) > 0:
			sm.applyMetadataSet(r.RawSet)
		case r.ID != "":
			sm.addMessage(r)
		default:
			// Metadata line (first) or partial metadata update.
			sm.setMetadata(r)
			if len(r.Messages) > 0 {
				var msgs []geminiRecord
				if err := json.Unmarshal(r.Messages, &msgs); err == nil {
					for _, msg := range msgs {
						sm.addMessage(msg)
					}
				}
			}
		}
	}
	sm.countTokens()
	return sm.session(path)
}

// parseLegacyJSON reads a pre-migration single-file session recording.
func (p *Provider) parseLegacyJSON(path string) *session.Session {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var record geminiRecord
	if err := json.Unmarshal(b, &record); err != nil {
		return nil
	}
	sm := newSessionMessages()
	sm.setMetadata(record)
	if len(record.Messages) > 0 {
		record.Directories = nil // legacy cwd comes from .project_root only
		var msgs []geminiRecord
		if err := json.Unmarshal(record.Messages, &msgs); err == nil {
			for _, msg := range msgs {
				sm.addMessage(msg)
			}
		}
	}
	sm.countTokens()
	return sm.session(path)
}

func (sm *sessionMessages) countTokens() {
	for _, msg := range sm.messages {
		if msg.Type == "gemini" && msg.Tokens != nil {
			sm.tokens.Input += msg.Tokens.Input
			sm.tokens.Output += msg.Tokens.Output
			sm.tokens.CacheRead += msg.Tokens.Cached
			// Gemini reports thought/tool tokens separately but they are
			// input-side usage in the shared schema.
			sm.tokens.CacheCreate += msg.Tokens.Thought + msg.Tokens.Tool
			sm.tokens.Turns++
		}
	}
}

func (sm *sessionMessages) project(path string) (string, string) {
	cwd := ""
	for _, dir := range sm.dirs {
		if strings.TrimSpace(dir) != "" {
			cwd = strings.TrimSpace(dir)
			break
		}
	}
	if cwd == "" {
		// Both current and legacy recordings put .project_root beside the
		// chats directory. Walk upward a couple of levels: test fixtures and
		// worktree layouts can differ by one directory.
		dir := filepath.Dir(path)
		for i := 0; i < 3 && cwd == ""; i++ {
			if b, err := os.ReadFile(filepath.Join(dir, ".project_root")); err == nil {
				cwd = strings.TrimSpace(string(b))
			} else {
				dir = filepath.Dir(dir)
			}
		}
	}
	// Gemini's marker can contain the absolute path twice in a row; keep
	// only the first copy.
	if half := len(cwd) / 2; half > 0 && cwd[:half] == cwd[half:] {
		cwd = cwd[:half]
	}
	projectLabel := "(unknown)"
	if cwd != "" {
		if base := filepath.Base(filepath.ToSlash(strings.TrimRight(cwd, "/\\"))); base != "" && base != "/" && base != "." {
			projectLabel = base
		}
	}
	return cwd, projectLabel
}

func (sm *sessionMessages) session(path string) *session.Session {
	if sm.sessionID == "" || sm.kind == "subagent" {
		return nil
	}
	cwd, projectLabel := sm.project(path)
	var prompts []session.Prompt
	asstCount := 0
	for _, id := range sm.order {
		msg, ok := sm.messages[id]
		if !ok {
			continue
		}
		switch msg.Type {
		case "user":
			text := extractText(msg.Content)
			if !isRealPrompt(text) {
				continue
			}
			prompts = append(prompts, session.Prompt{TS: msg.Timestamp, Text: text})
		case "gemini":
			asstCount++
		}
	}
	firstPrompt, lastPrompt := "", ""
	if len(prompts) > 0 {
		firstPrompt = prompts[0].Text
		lastPrompt = prompts[len(prompts)-1].Text
	}
	var tokens *session.TokenUsage
	if sm.tokens.Turns > 0 {
		t := sm.tokens
		tokens = &t
	}
	return &session.Session{
		Source:       "gemini",
		SessionID:    sm.sessionID,
		Path:         path,
		ProjectLabel: projectLabel,
		Cwd:          cwd,
		FirstTS:      sm.firstTS,
		LastTS:       sm.lastTS,
		FirstPrompt:  firstPrompt,
		LastPrompt:   lastPrompt,
		Prompts:      prompts,
		AsstCount:    asstCount,
		Tokens:       tokens,
		ResumeArgv:   []string{geminiBin(), "--resume", sm.sessionID},
	}
}

// isRealPrompt mirrors Gemini CLI's isIgnoredUserContent: slash commands,
// help, and injected context blocks are not user prompts.
func isRealPrompt(text string) bool {
	s := strings.TrimSpace(text)
	if s == "" {
		return false
	}
	for _, prefix := range []string{"/", "?", "<session_context>", "<hook_context>"} {
		if strings.HasPrefix(s, prefix) {
			return false
		}
	}
	return true
}

// extractText mirrors partListUnionToString for text parts: a string, or
// the concatenation of text parts in an array. Non-text parts get a compact
// descriptive marker instead of being silently dropped.
func extractText(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var s string
	if err := json.Unmarshal(raw, &s); err == nil {
		return strings.TrimSpace(s)
	}
	var parts []map[string]json.RawMessage
	if err := json.Unmarshal(raw, &parts); err == nil {
		var b strings.Builder
		for _, part := range parts {
			if text, ok := part["text"]; ok {
				var v string
				if err := json.Unmarshal(text, &v); err == nil {
					b.WriteString(v)
				}
				continue
			}
			for _, key := range []string{"functionCall", "functionResponse", "fileData", "inlineData", "thought"} {
				if v, ok := part[key]; ok {
					name := ""
					var fn struct {
						Name string `json:"name"`
					}
					if json.Unmarshal(v, &fn) == nil {
						name = fn.Name
					}
					if name != "" {
						b.WriteString("[" + key + ": " + name + "]")
					} else {
						b.WriteString("[" + key + "]")
					}
					break
				}
			}
		}
		return strings.TrimSpace(b.String())
	}
	// Legacy records sometimes store a single object rather than an array.
	var part map[string]json.RawMessage
	if err := json.Unmarshal(raw, &part); err == nil {
		if text, ok := part["text"]; ok {
			var v string
			if json.Unmarshal(text, &v) == nil {
				return strings.TrimSpace(v)
			}
		}
	}
	return ""
}

func findSessionFiles(root string) []string {
	var out []string
	_ = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			if d.Name() == "tool-outputs" || d.Name() == "checkpoints" {
				return filepath.SkipDir
			}
			return nil
		}
		name := d.Name()
		if !strings.HasPrefix(name, "session-") {
			return nil
		}
		if !strings.HasSuffix(name, ".jsonl") && !strings.HasSuffix(name, ".json") {
			return nil
		}
		out = append(out, path)
		return nil
	})
	return out
}

func parseSessionFile(path string) *session.Session {
	if strings.HasSuffix(path, ".jsonl") {
		return New().parseJSONL(path)
	}
	return New().parseLegacyJSON(path)
}

// sessionDateFromName extracts the YYYY-MM-DD prefix of a session filename
// (session-2026-04-15T07-00-...). Used only as a cheap pre-filter.
func sessionDateFromName(name string) (time.Time, bool) {
	rest := strings.TrimPrefix(name, "session-")
	if len(rest) < 10 {
		return time.Time{}, false
	}
	d, err := time.ParseInLocation("2006-01-02", rest[:10], time.UTC)
	if err != nil {
		return time.Time{}, false
	}
	return d, true
}

func cutoffForFilters(f session.Filters) *time.Time {
	if f.AllTime || f.Date != "" {
		return nil
	}
	days := f.Days
	if days < 0 {
		days = 3
	}
	now := time.Now()
	midnight := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	cutoff := midnight.AddDate(0, 0, -days)
	return &cutoff
}

func touchesDate(s *session.Session, day time.Time) bool {
	start := time.Date(day.Year(), day.Month(), day.Day(), 0, 0, 0, 0, time.UTC)
	end := start.Add(23*time.Hour + 59*time.Minute + 59*time.Second)
	fs, okF := textutil.ParseISO(s.FirstTS)
	ls, okL := textutil.ParseISO(s.LastTS)
	if !okF && !okL {
		return false
	}
	if !okF {
		fs = ls
	}
	if !okL {
		ls = fs
	}
	return !(ls.Before(start) || fs.After(end))
}

func (p *Provider) ListSessions(f session.Filters) ([]session.Session, error) {
	root := sessionRoot()
	cutoff := cutoffForFilters(f)
	var day *time.Time
	if f.Date != "" {
		if d, err := time.ParseInLocation("2006-01-02", f.Date, time.UTC); err == nil {
			day = &d
		} else {
			return nil, fmt.Errorf("invalid --date %q: want YYYY-MM-DD", f.Date)
		}
	}

	var out []session.Session
	seen := map[string]bool{}
	for _, path := range findSessionFiles(root) {
		if fdate, ok := sessionDateFromName(filepath.Base(path)); ok {
			if day != nil {
				wanted := time.Date(day.Year(), day.Month(), day.Day(), 0, 0, 0, 0, time.UTC)
				if !fdate.Equal(wanted) {
					continue
				}
			} else if cutoff != nil && fdate.Before(cutoff.Add(-24*time.Hour)) {
				// Same one-day slack for timezone drift as the other providers.
				continue
			}
		}
		s := parseSessionFile(path)
		if s == nil {
			continue
		}
		// Gemini can keep the same session in a legacy .json and its
		// migrated .jsonl; prefer whichever appears first (deterministic
		// WalkDir order) so the table never shows duplicates.
		if seen[s.SessionID] {
			continue
		}
		seen[s.SessionID] = true
		if f.Project != "" &&
			!strings.Contains(strings.ToLower(s.ProjectLabel), strings.ToLower(f.Project)) {
			continue
		}
		if day != nil {
			if !touchesDate(s, *day) {
				continue
			}
		} else if cutoff != nil {
			ls, ok := textutil.ParseISO(s.LastTS)
			if !ok || ls.Before(*cutoff) {
				continue
			}
		}
		out = append(out, *s)
	}
	return out, nil
}

func (p *Provider) LoadDetail(id string) (*session.Session, error) {
	for _, path := range findSessionFiles(sessionRoot()) {
		s := parseSessionFile(path)
		if s != nil && s.SessionID == id {
			return s, nil
		}
	}
	return nil, nil
}
