package main

import (
	"encoding/json"
	"strings"
	"testing"
)

const (
	hcaptchaSiteKey  = "10000000-ffff-ffff-ffff-000000000001"
	hcaptchaProxyStr = `{"type":"http","host":"203.0.113.7","port":8080,"login":"u","password":"secret-hcap-proxy-pass"}`
)

func TestHcaptchaSolveProxyless(t *testing.T) {
	api := newFakeAPI(t)
	api.nextState = `{"task_id":"TASK","status":"completed","answer":"P1_hcap_tok","metadata":{"solve_time_ms":4200,"user_agent":"Mozilla/5.0 Chrome/134.0","resp_key":"E0_resp_key"},"billing":{"charged":true}}`
	c := connect(t, testConfig(api), nil)

	res := c.call("skipcap_solve", `{"type":"hcaptcha","site_key":"`+hcaptchaSiteKey+`","page_url":"https://example.com/contact","user_agent":"Mozilla/5.0 Chrome/134.0"}`)
	if res.isError || res.field("status") != "completed" || res.field("answer") != "P1_hcap_tok" ||
		res.field("type") != "hcaptcha" || res.field("resp_key") != "E0_resp_key" ||
		res.field("user_agent") != "Mozilla/5.0 Chrome/134.0" {
		t.Fatalf("result: %+v", res)
	}
	mustContain(t, res.text,
		"Solved. answer: P1_hcap_tok  task_id: task-1  charged: true",
		"user_agent: Mozilla/5.0 Chrome/134.0",
		"resp_key: E0_resp_key",
		"put the token into the page",
	)

	sub := api.lastSubmit()
	var taskType, siteKey, websiteURL string
	_ = json.Unmarshal(sub["type"], &taskType)
	_ = json.Unmarshal(sub["site_key"], &siteKey)
	_ = json.Unmarshal(sub["website_url"], &websiteURL)
	if taskType != "hcaptcha" || siteKey != hcaptchaSiteKey || websiteURL != "https://example.com/contact" {
		t.Errorf("submit header: type=%q site_key=%q website_url=%q", taskType, siteKey, websiteURL)
	}
	var opts map[string]json.RawMessage
	_ = json.Unmarshal(sub["options"], &opts)
	if _, hasProxy := opts["proxy"]; hasProxy {
		t.Errorf("proxyless hcaptcha unexpectedly sent proxy: %s", string(opts["proxy"]))
	}
}

func TestHcaptchaSolveEnterpriseWithProxy(t *testing.T) {
	api := newFakeAPI(t)
	api.nextState = completedBody("TASK", "P1_ent_tok", true)
	c := connect(t, testConfig(api), nil)

	res := c.call("skipcap_solve", `{
		"type":"hcaptcha",
		"site_key":"`+hcaptchaSiteKey+`",
		"page_url":"https://example.com/login#/step-2",
		"proxy":`+hcaptchaProxyStr+`,
		"is_invisible":true,
		"rqdata":"secret-rqdata-value",
		"domain":"hcap.example.com",
		"user_agent":"Mozilla/5.0 Chrome/134.0",
		"fallback_to_actual_ua":false
	}`)
	if res.isError || res.field("answer") != "P1_ent_tok" {
		t.Fatalf("result: %+v", res)
	}
	if strings.Contains(res.text, "secret-hcap-proxy-pass") || strings.Contains(res.text, "secret-rqdata-value") {
		t.Error("secret proxy password or rqdata leaked in response text")
	}
	var opts struct {
		IsInvisible       bool `json:"is_invisible"`
		EnterprisePayload struct {
			RqData string `json:"rqdata"`
		} `json:"enterprise_payload"`
		Domain             string `json:"domain"`
		UserAgent          string `json:"user_agent"`
		FallbackToActualUA *bool  `json:"fallback_to_actual_ua"`
		Proxy              struct {
			Type string `json:"type"`
			Host string `json:"host"`
			Port int    `json:"port"`
		} `json:"proxy"`
	}
	_ = json.Unmarshal(api.lastSubmit()["options"], &opts)
	if !opts.IsInvisible || opts.EnterprisePayload.RqData != "secret-rqdata-value" ||
		opts.Domain != "hcap.example.com" || opts.UserAgent != "Mozilla/5.0 Chrome/134.0" ||
		opts.FallbackToActualUA == nil || *opts.FallbackToActualUA ||
		opts.Proxy.Type != "http" || opts.Proxy.Host != "203.0.113.7" || opts.Proxy.Port != 8080 {
		t.Errorf("options: %+v", opts)
	}
}

func TestHcaptchaArgumentChecksAndErrors(t *testing.T) {
	api := newFakeAPI(t)
	c := connect(t, testConfig(api), nil)
	cases := []struct {
		args, code, part string
	}{
		{`{"type":"hcaptcha","page_url":"https://example.com/"}`, "invalid_arguments", "hcaptcha needs site_key."},
		{`{"type":"hcaptcha","site_key":"` + hcaptchaSiteKey + `"}`, "invalid_arguments", "hcaptcha needs page_url."},
		{`{"type":"hcaptcha","site_key":"not-a-uuid","page_url":"https://example.com/"}`, "invalid_arguments", "36-character UUID"},
		{`{"type":"hcaptcha","site_key":"0x4AAAAAAAtest","page_url":"https://example.com/"}`, "site_key_mismatch", "type turnstile"},
		{`{"type":"hcaptcha","site_key":"6LeIxAcTAAAAAJcZVRqyHh71UMIEGNQ_MXjiZKhI","page_url":"https://example.com/"}`, "site_key_mismatch", "type recaptcha_v2 or recaptcha_v3"},
		{`{"type":"turnstile","site_key":"0x4A","page_url":"https://example.com/","rqdata":"abc"}`, "invalid_arguments", "rqdata is a field of hcaptcha, not of turnstile"},
	}
	for _, tc := range cases {
		res := c.call("skipcap_solve", tc.args)
		if !res.isError || res.errorCode() != tc.code {
			t.Errorf("%s: %+v", tc.args, res)
			continue
		}
		mustContain(t, res.text, tc.part)
	}
	if api.submitCount() != 0 {
		t.Errorf("%d tasks created for invalid hcaptcha arguments", api.submitCount())
	}

	api.submitReply = apiErrorReply(503, "hcaptcha_not_configured", 0)
	res := c.call("skipcap_solve", `{"type":"hcaptcha","site_key":"`+hcaptchaSiteKey+`","page_url":"https://example.com/"}`)
	if !res.isError || res.errorCode() != "hcaptcha_not_configured" || res.errorAction() != actionStop {
		t.Errorf("hcaptcha_not_configured: %+v", res)
	}
}

func TestListTypesIncludesHcaptcha(t *testing.T) {
	cfg := testConfig(nil)
	cfg.apiKey = ""
	c := connect(t, cfg, nil)
	res := c.call("skipcap_list_types", `{}`)
	if res.isError {
		t.Fatalf("list_types error: %s", res.text)
	}
	mustContain(t, res.text, "hcaptcha", "site_key, page_url", "resp_key")
}
