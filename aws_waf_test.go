package main

import (
	"encoding/json"
	"strings"
	"testing"
)

const awsWafProxyJSON = `{"type":"http","host":"203.0.113.7","port":8080,"login":"u","password":"secret-proxy-pass"}`

func TestAwsWafSolveURLOnly(t *testing.T) {
	api := newFakeAPI(t)
	api.nextState = `{"task_id":"TASK","status":"completed","answer":"waf-tok-123","metadata":{"solve_time_ms":2600,"user_agent":"Mozilla/5.0 Chrome/134.0"},"billing":{"charged":true}}`
	c := connect(t, testConfig(api), nil)

	res := c.call("skipcap_solve", `{"type":"aws_waf","page_url":"https://example.com/protected","proxy":`+awsWafProxyJSON+`,"user_agent":"Mozilla/5.0 Chrome/134.0"}`)
	if res.isError || res.field("status") != "completed" || res.field("answer") != "waf-tok-123" || res.field("type") != "aws_waf" {
		t.Fatalf("result: %+v", res)
	}
	mustContain(t, res.text,
		"Solved. answer: waf-tok-123  task_id: task-1  charged: true",
		"user_agent: Mozilla/5.0 Chrome/134.0",
		"aws-waf-token",
		"same proxy and User-Agent",
	)
	if strings.Contains(res.text, "secret-proxy-pass") {
		t.Error("proxy password leaked in response text")
	}

	sub := api.lastSubmit()
	var taskType, websiteURL string
	_ = json.Unmarshal(sub["type"], &taskType)
	_ = json.Unmarshal(sub["website_url"], &websiteURL)
	if taskType != "aws_waf" || websiteURL != "https://example.com/protected" {
		t.Errorf("submit header: type=%q website_url=%q", taskType, websiteURL)
	}
	var opts struct {
		UserAgent string `json:"user_agent"`
		Proxy     struct {
			Type     string `json:"type"`
			Host     string `json:"host"`
			Port     int    `json:"port"`
			Login    string `json:"login"`
			Password string `json:"password"`
		} `json:"proxy"`
	}
	_ = json.Unmarshal(sub["options"], &opts)
	if opts.UserAgent != "Mozilla/5.0 Chrome/134.0" || opts.Proxy.Type != "http" || opts.Proxy.Host != "203.0.113.7" || opts.Proxy.Port != 8080 {
		t.Errorf("options: %+v", opts)
	}
}

func TestAwsWafSolveWithGokuProps(t *testing.T) {
	api := newFakeAPI(t)
	api.nextState = completedBody("TASK", "waf-tok-full", true)
	c := connect(t, testConfig(api), nil)

	res := c.call("skipcap_solve", `{
		"type":"aws_waf",
		"page_url":"https://example.com/protected",
		"proxy":`+awsWafProxyJSON+`,
		"key":"k-val",
		"iv":"iv-val",
		"context":"ctx-val",
		"challenge_script":"https://cdn.example.com/challenge.js",
		"captcha_script":"https://cdn.example.com/captcha.js"
	}`)
	if res.isError || res.field("answer") != "waf-tok-full" {
		t.Fatalf("result: %+v", res)
	}
	var opts struct {
		Key             string `json:"key"`
		IV              string `json:"iv"`
		Context         string `json:"context"`
		ChallengeScript string `json:"challenge_script"`
		CaptchaScript   string `json:"captcha_script"`
	}
	_ = json.Unmarshal(api.lastSubmit()["options"], &opts)
	if opts.Key != "k-val" || opts.IV != "iv-val" || opts.Context != "ctx-val" ||
		opts.ChallengeScript != "https://cdn.example.com/challenge.js" ||
		opts.CaptchaScript != "https://cdn.example.com/captcha.js" {
		t.Errorf("options: %+v", opts)
	}
}

func TestAwsWafArgumentChecks(t *testing.T) {
	api := newFakeAPI(t)
	c := connect(t, testConfig(api), nil)
	cases := []struct {
		args, part string
	}{
		{`{"type":"aws_waf","page_url":"https://example.com/"}`, "aws_waf needs proxy."},
		{`{"type":"aws_waf","proxy":` + awsWafProxyJSON + `}`, "aws_waf needs page_url."},
		{`{"type":"aws_waf","page_url":"https://example.com/","proxy":` + awsWafProxyJSON + `,"key":"k"}`, "key, iv and context go together"},
		{`{"type":"aws_waf","page_url":"https://example.com/","proxy":` + awsWafProxyJSON + `,"key":"k","iv":"i"}`, "key, iv and context go together"},
		{`{"type":"aws_waf","page_url":"https://example.com/","proxy":` + awsWafProxyJSON + `,"iv":"i","context":"c"}`, "key, iv and context go together"},
		{`{"type":"aws_waf","page_url":"https://example.com/","proxy":` + awsWafProxyJSON + `,"challenge_script":"ftp://example.com/c.js"}`, "challenge_script must be a full http:// or https:// URL"},
		{`{"type":"aws_waf","page_url":"https://example.com/","proxy":` + awsWafProxyJSON + `,"captcha_script":"not-a-url"}`, "captcha_script must be a full http:// or https:// URL"},
		{`{"type":"turnstile","site_key":"0x4A","page_url":"https://example.com/","key":"k"}`, "key is a field of aws_waf, not of turnstile"},
	}
	for _, tc := range cases {
		res := c.call("skipcap_solve", tc.args)
		if !res.isError || res.errorCode() != "invalid_arguments" {
			t.Errorf("%s: %+v", tc.args, res)
			continue
		}
		mustContain(t, res.text, tc.part)
	}
	if api.submitCount() != 0 {
		t.Errorf("%d tasks created for invalid aws_waf arguments", api.submitCount())
	}
}

func TestAwsWafFailureGuidance(t *testing.T) {
	t.Run("gokuProps failure asks to reload fresh values", func(t *testing.T) {
		api := newFakeAPI(t)
		api.nextState = failedBody("TASK", "ERROR_CAPTCHA_UNSOLVABLE", false)
		c := connect(t, testConfig(api), nil)

		res := c.call("skipcap_solve", `{"type":"aws_waf","page_url":"https://example.com/","proxy":`+awsWafProxyJSON+`,"key":"k","iv":"i","context":"c"}`)
		if !res.isError || res.errorAction() != actionFix {
			t.Fatalf("result: %+v", res)
		}
		mustContain(t, res.text, "read fresh key, iv and context values")
		if strings.Contains(res.text, "chlPageData") || strings.Contains(res.text, "same arguments") {
			t.Errorf("wrong retry guidance for aws_waf challenge:\n%s", res.text)
		}
	})

	t.Run("url-only failure allows retry", func(t *testing.T) {
		api := newFakeAPI(t)
		api.nextState = failedBody("TASK", "ERROR_CAPTCHA_UNSOLVABLE", false)
		c := connect(t, testConfig(api), nil)

		res := c.call("skipcap_solve", `{"type":"aws_waf","page_url":"https://example.com/","proxy":`+awsWafProxyJSON+`}`)
		if !res.isError || res.errorAction() != actionSameOnce {
			t.Fatalf("result: %+v", res)
		}
	})

	t.Run("bad proxy does not suggest leaving proxy out", func(t *testing.T) {
		api := newFakeAPI(t)
		api.nextState = failedBody("TASK", "ERROR_BAD_PROXY", false)
		c := connect(t, testConfig(api), nil)

		res := c.call("skipcap_solve", `{"type":"aws_waf","page_url":"https://example.com/","proxy":`+awsWafProxyJSON+`}`)
		if !res.isError || res.errorCode() != "ERROR_BAD_PROXY" {
			t.Fatalf("result: %+v", res)
		}
		if strings.Contains(res.text, "leave proxy out") {
			t.Errorf("aws_waf cannot omit proxy:\n%s", res.text)
		}
		mustContain(t, res.text, "pass another working proxy")
	})

	t.Run("api error codes invalid_params and aws_waf_not_configured", func(t *testing.T) {
		for _, tc := range []struct {
			status int
			code   string
			action string
		}{
			{422, "invalid_params", actionFix},
			{503, "aws_waf_not_configured", actionStop},
		} {
			api := newFakeAPI(t)
			api.submitReply = apiErrorReply(tc.status, tc.code, 0)
			c := connect(t, testConfig(api), nil)
			res := c.call("skipcap_solve", `{"type":"aws_waf","page_url":"https://example.com/","proxy":`+awsWafProxyJSON+`}`)
			if !res.isError || res.errorCode() != tc.code || res.errorAction() != tc.action {
				t.Errorf("%s: %+v", tc.code, res)
			}
		}
	})
}

func TestListTypesIncludesAwsWaf(t *testing.T) {
	cfg := testConfig(nil)
	cfg.apiKey = ""
	c := connect(t, cfg, nil)
	res := c.call("skipcap_list_types", `{}`)
	if res.isError {
		t.Fatalf("list_types error: %s", res.text)
	}
	mustContain(t, res.text, "aws_waf", "page_url, proxy", "aws-waf-token")
}
