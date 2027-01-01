package main

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	skipcap "github.com/skipcap-api/skipcap-go"
)

// Human-readable text blocks matching structuredContent, since many MCP hosts
// pass only the text content to the model.

func nextAfterAnswer(captchaType string) string {
	switch captchaType {
	case "image", "text":
		return "type the answer into the CAPTCHA field and submit. When the site has answered, call skipcap_report: good if it accepted the answer, bad if it rejected it."
	case "grid":
		return "click the tiles listed in the answer; click:none means no tile matches. If clicked tiles show new pictures, take a new screenshot and call skipcap_solve with it. When the site has answered, call skipcap_report."
	case "recaptcha_v2", "recaptcha_v3", "turnstile", "hcaptcha":
		return "put the token into the page and submit the form. When the site has answered, call skipcap_report: good if it accepted the answer, bad if it rejected it."
	case "aws_waf":
		return "set the returned answer as the aws-waf-token cookie for the site and reload or resend your request through the same proxy and User-Agent. When the site has answered, call skipcap_report: good if it accepted the cookie, bad if it rejected it."
	case "akamai_web":
		return "send the returned JSON payload in your next request to the page or API, keeping your client IP, headers and cookies aligned, and call skipcap_report: good if the site accepted it, bad if it rejected it."
	}
	return "use the answer on the page at once. When the site has answered, call skipcap_report: good if it accepted the answer, bad if it rejected it."
}

func completedResult(sol *skipcap.Solution, captchaType string, charged *bool) *mcp.CallToolResult {
	next := nextAfterAnswer(captchaType)
	out := taskOutput{
		Status:      "completed",
		TaskID:      sol.TaskID,
		Type:        captchaType,
		Answer:      sol.Answer,
		UserAgent:   sol.UserAgent,
		RespKey:     sol.RespKey,
		SolveTimeMs: sol.SolveTime.Milliseconds(),
		Charged:     charged,
		Next:        next,
	}
	var b strings.Builder
	fmt.Fprintf(&b, "Solved. answer: %s  task_id: %s", sol.Answer, sol.TaskID)
	if charged != nil {
		fmt.Fprintf(&b, "  charged: %t", *charged)
	}
	if sol.UserAgent != "" {
		fmt.Fprintf(&b, "\nuser_agent: %s (submit the token with this User-Agent)", sol.UserAgent)
	}
	if sol.RespKey != "" {
		fmt.Fprintf(&b, "\nresp_key: %s", sol.RespKey)
	}
	b.WriteString("\nNext: " + next)
	return result(b.String(), encodeOutput(json.Marshal(out)), false)
}

func processingResult(taskID, captchaType string) *mcp.CallToolResult {
	next := "call skipcap_get_result with task_id " + taskID + " now; it waits for the answer and creates no new task."
	out := taskOutput{Status: "processing", TaskID: taskID, Type: captchaType, Next: next}
	text := fmt.Sprintf("Not ready yet. status: processing  task_id: %s\nNext: %s", taskID, next)
	return result(text, encodeOutput(json.Marshal(out)), false)
}
