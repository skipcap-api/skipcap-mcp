package main

import (
	"context"
	"encoding/json"
	"flag"
	"os"
	"slices"
	"strings"
	"testing"
)

var update = flag.Bool("update", false, "rewrite testdata/tools.golden.json")

func TestApiCodesHaveValidMetadata(t *testing.T) {
	if len(apiCodes) < 40 {
		t.Fatalf("only %d apiCodes entries defined", len(apiCodes))
	}
	validActions := []string{actionFix, actionSameOnce, actionWait, actionStop}
	for code, entry := range apiCodes {
		if strings.TrimSpace(entry.what) == "" {
			t.Errorf("%s: empty description", code)
		}
		if !slices.Contains(validActions, entry.action) {
			t.Errorf("%s: invalid action %q", code, entry.action)
		}
		if strings.TrimSpace(apiError(code, errorContext{}).Next) == "" {
			t.Errorf("%s: empty resolved next guidance for action %s", code, entry.action)
		}
	}
}

func TestInstructionsLength(t *testing.T) {
	if strings.TrimSpace(instructions) == "" {
		t.Fatal("instructions are empty")
	}
	if len(instructions) > 512 {
		t.Errorf("instructions are %d characters, over 512", len(instructions))
	}
}

// TestToolsListSnapshot verifies the public tools/list schema matches the golden file.
// Update intentionally with go test -run Snapshot -update.
func TestToolsListSnapshot(t *testing.T) {
	c := connect(t, testConfig(nil), nil)
	list, err := c.session.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	names := []string{}
	for _, tool := range list.Tools {
		names = append(names, tool.Name)
	}
	if strings.Join(names, ",") != "skipcap_solve,skipcap_get_result,skipcap_report,skipcap_balance,skipcap_list_types" {
		t.Errorf("tools %v", names)
	}
	got, _ := json.MarshalIndent(list.Tools, "", "  ")
	got = append(got, '\n')
	const golden = "testdata/tools.golden.json"
	if *update {
		if err := os.WriteFile(golden, got, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(golden)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(want) {
		t.Errorf("tools/list differs from %s; a new description needs a new round of agent tests", golden)
	}
}
