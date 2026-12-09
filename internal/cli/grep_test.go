package cli

import (
	"reflect"
	"testing"
)

func TestNormalizePreservesRepeatedGrepFlags(t *testing.T) {
	command, args := normalize([]string{"list", "--grep", "subscription", "--grep", "table"})
	if command != "list" {
		t.Fatalf("command = %q, want list", command)
	}
	want := []string{"--grep", "subscription", "--grep", "table"}
	if !reflect.DeepEqual(args, want) {
		t.Fatalf("args = %#v, want %#v", args, want)
	}
}
