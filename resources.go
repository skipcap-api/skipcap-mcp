package main

import (
	"context"
	"embed"
	"encoding/json"
	"fmt"
	"io/fs"
	"path"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// Embedded documentation bundle served as MCP resources.
//
//go:embed internal/docs/files
var docFiles embed.FS

const docRoot = "internal/docs/files"

// resourceURI maps a documentation path to its skipcap:// MCP resource URI.
func resourceURI(sitePath string) string {
	if sitePath == "agent-docs/capabilities.json" {
		return "skipcap://capabilities.json"
	}
	return "skipcap://docs/" + strings.TrimPrefix(sitePath, "docs/")
}

func mimeType(name string) string {
	switch path.Ext(name) {
	case ".md":
		return "text/markdown"
	case ".json":
		return "application/json"
	}
	return "text/plain"
}

// title is the first heading of a markdown document.
func title(body string) string {
	for line := range strings.Lines(body) {
		if heading, ok := strings.CutPrefix(strings.TrimSpace(line), "# "); ok {
			return heading
		}
	}
	return ""
}

func addResources(srv *mcp.Server) error {
	return fs.WalkDir(docFiles, docRoot, func(file string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		body, err := docFiles.ReadFile(file)
		if err != nil {
			return err
		}
		sitePath := strings.TrimPrefix(file, docRoot+"/")
		uri := resourceURI(sitePath)
		text := string(body)
		resource := &mcp.Resource{
			URI:      uri,
			Name:     strings.TrimPrefix(uri, "skipcap://"),
			Title:    title(text),
			MIMEType: mimeType(sitePath),
			Size:     int64(len(body)),
		}
		srv.AddResource(resource, func(context.Context, *mcp.ReadResourceRequest) (*mcp.ReadResourceResult, error) {
			return &mcp.ReadResourceResult{Contents: []*mcp.ResourceContents{{URI: uri, MIMEType: resource.MIMEType, Text: text}}}, nil
		})
		return nil
	})
}

// typeStatuses reads the status of each task type from capabilities.json of the build.
func typeStatuses() map[string]string {
	statuses := map[string]string{}
	body, err := docFiles.ReadFile(docRoot + "/agent-docs/capabilities.json")
	if err != nil {
		return statuses
	}
	var file struct {
		Capabilities []struct {
			Status   string  `json:"status"`
			TaskType *string `json:"task_type"`
		} `json:"capabilities"`
	}
	if json.Unmarshal(body, &file) != nil {
		return statuses
	}
	for _, c := range file.Capabilities {
		if c.TaskType != nil {
			statuses[*c.TaskType] = c.Status
		}
	}
	return statuses
}

type typeEntry struct {
	name, required, optional, marks, values, answer string
}

var typeEntries = map[string]typeEntry{
	"recaptcha_v2": {
		name:     "reCAPTCHA v2: checkbox, its image challenge, invisible v2, also Enterprise",
		required: "site_key, page_url",
		optional: "proxy",
		marks:    `class g-recaptcha, a script or iframe from google.com/recaptcha or recaptcha.net; invisible: data-size="invisible"`,
		values:   "site_key: data-sitekey of the widget, or k= of the iframe URL; page_url: full address of the page",
		answer:   "a token, valid 2 minutes",
	},
	"recaptcha_v3": {
		name:     "reCAPTCHA v3 without a checkbox, also Enterprise",
		required: "site_key, page_url, action",
		marks:    "the page loads api.js?render=KEY and calls grecaptcha.execute(KEY, {action})",
		values:   "site_key: KEY of render=; action: the action passed to grecaptcha.execute",
		answer:   "a token, valid 2 minutes",
	},
	"turnstile": {
		name:     "Cloudflare Turnstile widget and the full-page Cloudflare check",
		required: "site_key, page_url; for the full-page check also page_data",
		optional: "action, data, user_agent, proxy",
		marks:    `class cf-turnstile, script from challenges.cloudflare.com; full-page check: "Just a moment..."`,
		values:   "site_key: data-sitekey or sitekey=; action: data-action; data: cData; page_data: chlPageData",
		answer:   "a token, valid 5 minutes; send it with user_agent if the result has one",
	},
	"aws_waf": {
		name:     "AWS WAF silent JS challenge and interactive CAPTCHA",
		required: "page_url, proxy",
		optional: "user_agent, key, iv, context, challenge_script, captcha_script",
		marks:    "HTTP 202 with x-amzn-waf-action: challenge (challenge.js), HTTP 405 with x-amzn-waf-action: captcha (captcha.js), or window.gokuProps",
		values:   "page_url: full protected page address; proxy: your proxy object (required); user_agent: your browser User-Agent; optional key, iv and context from window.gokuProps only when opening page_url directly does not show the check",
		answer:   "an aws-waf-token cookie value; send it through the same proxy and with user_agent if the result has one",
	},
	"hcaptcha": {
		name:     "hCaptcha checkbox, invisible and Enterprise (rqdata)",
		required: "site_key, page_url",
		optional: "proxy, is_invisible, rqdata, domain, user_agent, fallback_to_actual_ua",
		marks:    `class h-captcha, script or iframe from hcaptcha.com; invisible: data-size="invisible"`,
		values:   "site_key: 36-character UUID from data-sitekey or sitekey=; page_url: full address of the page; rqdata: Enterprise challenge string when present",
		answer:   "a token (and optional resp_key for Enterprise); send it with user_agent if the result has one",
	},
	"akamai_web": {
		name:     "Akamai Web challenge payload (sensor_v2, sensor_v3, sbsd, interstitial, sec_cpt)",
		required: "material (with family); page_url and material.script_url for non-sec_cpt flows; sec_cpt_challenge and sec_cpt_cookie for sec_cpt",
		optional: "profile, user_agent, accept_language, cookies, client_ip, script, script_hash, script_units, xhr_overrides, abck, bmsz, context",
		marks:    "Akamai _abck, bm_sz or ak_bmsc cookies, Akamai sensor script, /_sec/cp_challenge or sbsd challenge",
		values:   "page_url: full http(s) address; material.family: sensor_v2, sensor_v3, sbsd, interstitial or sec_cpt; pass client cookies and script/challenge inputs in material",
		answer:   "a JSON string with the payload, headers or continuation token to submit in your next request",
	},
	"image": {
		name:     "distorted text in a picture",
		required: "one of image_path, image_url, image_base64",
		optional: "instructions, case_sensitive",
		marks:    "a picture of letters or digits next to an input field",
		values:   "image_path: absolute path of a PNG, JPEG or GIF file",
		answer:   "the text",
	},
	"grid": {
		name:     "a picture of tiles to select",
		required: "one of image_path, image_url, image_base64; instructions",
		optional: "rows, cols",
		marks:    "a grid of pictures with a task such as 'Select all images with a bus'",
		values:   "instructions: the task text, up to 140 characters",
		answer:   "tiles such as click:1/4/7, or click:none",
	},
	"text": {
		name:     "a question in words",
		required: "text",
		optional: "instructions",
		marks:    "a question to answer in a text field",
		values:   "text: the question as it is",
		answer:   "the answer",
	},
}

type typeOutput struct {
	Type     string `json:"type"`
	Name     string `json:"name"`
	Status   string `json:"status"`
	Needs    string `json:"needs"`
	Optional string `json:"optional,omitempty"`
	Marks    string `json:"marks"`
	Values   string `json:"values"`
	Answer   string `json:"answer"`
}

type typesOutput struct {
	Types         []typeOutput `json:"types"`
	Documentation string       `json:"documentation"`
}

const typesIntro = "CAPTCHA types of skipcap_solve. Use a type only when the page shows its marks; a widget from another vendor is none of them."

// typesList is the answer of skipcap_list_types, as text and as structure.
func typesList() (string, typesOutput) {
	statuses := typeStatuses()
	out := typesOutput{Documentation: "skipcap://docs/llms.txt"}
	var b strings.Builder
	b.WriteString(typesIntro + "\n")
	for _, name := range captchaTypes {
		e := typeEntries[name]
		status := statuses[name]
		if status == "" {
			status = "unknown"
		}
		out.Types = append(out.Types, typeOutput{Type: name, Name: e.name, Status: status, Needs: e.required,
			Optional: e.optional, Marks: e.marks, Values: e.values, Answer: e.answer})
		fmt.Fprintf(&b, "\n%s (%s), status: %s\n  needs: %s\n", name, e.name, status, e.required)
		if e.optional != "" {
			fmt.Fprintf(&b, "  optional: %s\n", e.optional)
		}
		fmt.Fprintf(&b, "  marks on the page: %s\n  where to find values: %s\n  answer: %s\n", e.marks, e.values, e.answer)
	}
	b.WriteString("\nFull documentation: resource skipcap://docs/llms.txt\n")
	return b.String(), out
}
