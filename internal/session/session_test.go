package session

import "testing"

func TestMatchesGrepUsesCaseInsensitiveANDAcrossPrompts(t *testing.T) {
	s := Session{Prompts: []Prompt{{Text: "Find polar_subscription_data"}, {Text: "Review billing schema"}}}
	if !s.MatchesGrep([]string{"POLAR_subscription", "billing"}) {
		t.Fatal("all case-insensitive terms should match across user prompts")
	}
	if s.MatchesGrep([]string{"subscription", "missing"}) {
		t.Fatal("a missing AND term must reject the session")
	}
}

func TestMatchesGrepIgnoresEmptyQueriesAndNonUserMetadata(t *testing.T) {
	s := Session{Title: "secret title", Subtitle: "secret plan", Prompts: []Prompt{{Text: "ordinary prompt"}}}
	if !s.MatchesGrep([]string{"", "  "}) {
		t.Fatal("empty queries should not filter sessions")
	}
	if s.MatchesGrep([]string{"secret"}) {
		t.Fatal("search should only scan user prompts")
	}
}
