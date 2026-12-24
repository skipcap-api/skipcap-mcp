package main

import (
	"context"
	"encoding/json"
	"flag"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"
)

var update = flag.Bool("update", false, "rewrite testdata/tools.golden.json")

// Files of the monorepo; in the public repository of the server they are
// absent and these checks are skipped.
const (
	catalogFile        = "../web/src/content/error-codes/catalog.ts"
	toolsSpecFile      = "../docs/specs/spec-skipcap-mcp/tools.md"
	siteForbiddenTerms = "../web/scripts/forbidden-terms.json"
)

func readOptional(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		t.Skipf("%s is not here", path)
	}
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestEveryCatalogCodeHasAText(t *testing.T) {
	source := readOptional(t, catalogFile)
	entry := regexp.MustCompile(`(?m)^\s+(\w+): \{ group: "\w+", retry: "(\w+)" \},$`)
	actions := map[string][]string{
		"fix":         {actionFix, actionStop},
		"check":       {actionFix, actionStop},
		"later":       {actionWait},
		"resend":      {actionSameOnce},
		"result":      {actionSameOnce},
		"limit":       {actionStop},
		"unavailable": {actionStop},
		"never":       {actionStop},
		"report":      {actionStop},
	}
	seen := map[string]bool{}
	for _, m := range entry.FindAllStringSubmatch(source, -1) {
		code, retry := m[1], m[2]
		seen[code] = true
		text, ok := apiCodes[code]
		if !ok {
			t.Errorf("%s of the catalog has no text here", code)
			continue
		}
		if !slices.Contains(actions[retry], text.action) {
			t.Errorf("%s: retry %s of the catalog, action %s here", code, retry, text.action)
		}
	}
	if len(seen) < 40 {
		t.Fatalf("only %d codes read from the catalog", len(seen))
	}
	for code := range apiCodes {
		if !seen[code] {
			t.Errorf("%s is not a code of the catalog", code)
		}
	}
}

// publicTexts is every text an agent or a catalog can see.
func publicTexts(t *testing.T) map[string]string {
	texts := map[string]string{
		"instructions": instructions,
		"usage":        usage,
		"types":        typesIntro,
	}
	for _, tool := range toolDefinitions(45 * time.Second) {
		schema, _ := json.Marshal(tool.InputSchema)
		texts[tool.Name] = tool.Title + "\n" + tool.Description + "\n" + string(schema)
	}
	text, _ := typesList()
	texts["types"] = text
	for code, text := range apiCodes {
		for _, ctx := range []errorContext{{}, {taskFailed: true}, {taskFailed: true, challenge: true}} {
			texts["error "+code] += text.what + " " + apiError(code, ctx).text()
		}
	}
	own := []*toolError{errMissingKey(), errArguments("x."), errForeignSiteKey(), errOtherKind("reCAPTCHA", "recaptcha_v2"),
		errImageNotFound("/x"), errImageFormat(), errImageDownload("timeout"), errSessionLimit(100), errUnreachable(502),
		apiError("unknown_code", errorContext{}), apiError("unknown_code", errorContext{taskFailed: true}),
		errSameCallBusy(), errCancelled(""), errCancelled("task-1")}
	for _, e := range own {
		texts["error "+e.Code] += e.text()
	}
	if readme, err := os.ReadFile("README.md"); err == nil {
		texts["README.md"] = string(readme)
	} else {
		t.Error("README.md is missing")
	}
	for _, path := range []string{
		"CHANGELOG.md",
		"server.json",
		"mcpb/manifest.json",
		"npm/skipcap-mcp/package.json",
	} {
		data, err := os.ReadFile(path)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			t.Errorf("%s: %v", path, err)
			continue
		}
		texts[path] = string(data)
	}
	return texts
}

func TestPublicTextHasNoInternals(t *testing.T) {
	if len(instructions) > 512 {
		t.Errorf("instructions are %d characters, over 512", len(instructions))
	}
	texts := publicTexts(t)
	type term struct {
		Name    string `json:"name"`
		Pattern string `json:"pattern"`
		Flags   string `json:"flags"`
	}
	data, err := os.ReadFile(siteForbiddenTerms)
	if os.IsNotExist(err) {
		// Monorepo policy list is absent in the standalone public repository.
		return
	}
	if err != nil {
		t.Fatal(err)
	}
	var siteTerms []term
	if err := json.Unmarshal(data, &siteTerms); err != nil {
		t.Fatal(err)
	}
	patterns := map[string]*regexp.Regexp{}
	for _, st := range siteTerms {
		prefix := ""
		if strings.Contains(st.Flags, "i") {
			prefix = "(?i)"
		}
		re, err := regexp.Compile(prefix + st.Pattern)
		if err != nil {
			t.Logf("site term %q is not RE2: %v", st.Name, err)
			continue
		}
		patterns[st.Name] = re
	}
	for where, text := range texts {
		// Public error codes may carry such words in their names.
		text = regexp.MustCompile(`\b[a-z]+_not_configured\b`).ReplaceAllString(text, "")
		for name, re := range patterns {
			if found := re.FindString(text); found != "" {
				t.Errorf("%s: %q (%s)", where, found, name)
			}
		}
	}
}

func TestToolTextsAreTheSpec(t *testing.T) {
	spec := readOptional(t, toolsSpecFile)
	blocks := regexp.MustCompile("(?s)```text\n(.*?)\n```").FindAllStringSubmatch(spec, -1)
	want := []string{instructions, solveDescription, getResultDescription, reportDescription, balanceDescription, listTypesDescription}
	if len(blocks) < len(want) {
		t.Fatalf("%d text blocks in tools.md", len(blocks))
	}
	for i, text := range want {
		if got := withWindow(text, 45*time.Second); got != blocks[i][1] {
			t.Errorf("text %d differs from tools.md:\n--- here\n%s\n--- tools.md\n%s", i, got, blocks[i][1])
		}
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
