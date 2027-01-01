package main

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestAkamaiWebSolveSensorV3(t *testing.T) {
	api := newFakeAPI(t)
	api.nextState = `{"task_id":"TASK","status":"completed","answer":"{\"payload\":\"v1_ok\"}","metadata":{"solve_time_ms":410},"billing":{"charged":true}}`
	c := connect(t, testConfig(api), nil)

	res := c.call("skipcap_solve", `{
		"type":"akamai_web",
		"page_url":"https://example.com/checkout",
		"user_agent":"Mozilla/5.0 Chrome/136.0",
		"accept_language":"en-US,en;q=0.9",
		"cookies":{"ak_bmsc":"secret-ak-bmsc"},
		"material":{
			"family":"sensor_v3",
			"profile":"mac154",
			"script_url":"https://example.com/sensor.js",
			"client_ip":"203.0.113.10",
			"abck":"",
			"bmsz":"secret-bmsz",
			"script_units":[
				{"src":"https://example.com/sensor.js","code":"window._secret=1;"},
				{"src":"   ","code":"window._inline=1;"}
			],
			"xhr_overrides":[{"url_contains":"/aux/secret-route","status":200,"body":"secret-body","content_type":"text/plain"}],
			"timer_ticks":0,
			"emit_judge_probe":false
		}
	}`)
	if res.isError || res.field("status") != "completed" || res.field("type") != "akamai_web" {
		t.Fatalf("result: %+v", res)
	}
	mustContain(t, res.text,
		"Solved. answer:",
		"task_id: task-1  charged: true",
		"send the returned JSON payload in your next request",
	)
	for _, secret := range []string{"secret-ak-bmsc", "secret-bmsz", "secret-route", "secret-body"} {
		if strings.Contains(res.text, secret) {
			t.Errorf("secret %q leaked in tool text", secret)
		}
	}

	sub := api.lastSubmit()
	if _, hasOpts := sub["options"]; hasOpts {
		t.Fatalf("akamai_web must not send options wrapper: %s", sub["options"])
	}
	var got struct {
		Type           string            `json:"type"`
		PageURL        string            `json:"page_url"`
		UserAgent      string            `json:"user_agent"`
		AcceptLanguage string            `json:"accept_language"`
		Cookies        map[string]string `json:"cookies"`
		Material       struct {
			Family      string  `json:"family"`
			Abck        *string `json:"abck"`
			Bmsz        *string `json:"bmsz"`
			SbsdO       *string `json:"sbsd_o"`
			ScriptUnits []struct {
				Src  string `json:"src"`
				Code string `json:"code"`
			} `json:"script_units"`
			XhrOverrides []struct {
				URLContains string  `json:"url_contains"`
				Status      int     `json:"status"`
				Body        string  `json:"body"`
				ContentType *string `json:"content_type"`
			} `json:"xhr_overrides"`
			TimerTicks     *int  `json:"timer_ticks"`
			EmitJudgeProbe *bool `json:"emit_judge_probe"`
		} `json:"material"`
	}
	raw, _ := json.Marshal(sub)
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	if got.Type != "akamai_web" || got.PageURL != "https://example.com/checkout" ||
		got.UserAgent != "Mozilla/5.0 Chrome/136.0" || got.AcceptLanguage != "en-US,en;q=0.9" ||
		got.Cookies["ak_bmsc"] != "secret-ak-bmsc" ||
		got.Material.Family != "sensor_v3" || got.Material.Abck == nil || *got.Material.Abck != "" ||
		got.Material.Bmsz == nil || *got.Material.Bmsz != "secret-bmsz" || got.Material.SbsdO != nil ||
		len(got.Material.ScriptUnits) != 2 || got.Material.ScriptUnits[1].Src != "" || got.Material.ScriptUnits[1].Code != "window._inline=1;" ||
		len(got.Material.XhrOverrides) != 1 ||
		got.Material.TimerTicks == nil || *got.Material.TimerTicks != 0 ||
		got.Material.EmitJudgeProbe == nil || *got.Material.EmitJudgeProbe {
		t.Fatalf("unexpected submitted payload: %+v", got)
	}
}

func TestAkamaiWebArgumentChecks(t *testing.T) {
	api := newFakeAPI(t)
	c := connect(t, testConfig(api), nil)
	cases := []struct {
		args, part string
	}{
		{`{"type":"akamai_web","page_url":"https://example.com/"}`, "akamai_web needs material."},
		{`{"type":"akamai_web","page_url":"https://example.com/","material":{"family":"sensor_v3","unknown_nested":1}}`, "valid JSON object"},
		{`{"type":"akamai_web","page_url":"https://example.com/","material":{"family":"bogus"}}`, "material.family must be"},
		{`{"type":"akamai_web","material":{"family":"sensor_v3"}}`, "akamai_web needs page_url for sensor_v3."},
		{`{"type":"akamai_web","page_url":"https://user:pass@example.com/","material":{"family":"sensor_v3","script_url":"https://example.com/s.js"}}`, "without userinfo"},
		{`{"type":"akamai_web","page_url":"https://example.com:/","material":{"family":"sensor_v3","script_url":"https://example.com/s.js"}}`, "without userinfo"},
		{`{"type":"akamai_web","page_url":"https://example.com/","material":{"family":"sensor_v3","script_url":"https://user:pass@example.com/s.js"}}`, "no userinfo"},
		{`{"type":"akamai_web","page_url":"https://example.com/","material":{"family":"sensor_v3","script_url":"https://example.com:/s.js"}}`, "no userinfo"},
		{`{"type":"akamai_web","page_url":"https://user:pass@example.com/","material":{"family":"sec_cpt","sec_cpt_cookie":"seed~sig","sec_cpt_challenge":{"token":"tok","timestamp":100,"nonce":"n","difficulty":10,"count":1}}}`, "without userinfo"},
		{`{"type":"akamai_web","material":{"family":"sec_cpt"}}`, "akamai_web sec_cpt requires"},
		{`{"type":"akamai_web","material":{"family":"sec_cpt","sec_cpt_cookie":"seed~sig","sec_cpt_challenge":{"token":"tok","timestamp":100,"nonce":"n","difficulty":10,"count":1,"cpu":true}}}`, "cpu must be omitted or false"},
		{`{"type":"akamai_web","page_url":"https://example.com/","material":{"family":"sensor_v3","script_units":[{"src":"","code":"  "}]}}`, "require non-empty code."},
		{`{"type":"akamai_web","page_url":"https://example.com/","material":{"family":"sensor_v3","xhr_overrides":[{"url_contains":"/a","status":99,"body":""}]}}`, "100 to 599"},
		{`{"type":"turnstile","site_key":"0x4A","page_url":"https://example.com/","material":{"family":"sensor_v3"}}`, "material is a field of akamai_web, not of turnstile"},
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
		t.Errorf("%d tasks created for invalid akamai_web arguments", api.submitCount())
	}
}

func TestAkamaiWebFailureGuidanceAndErrors(t *testing.T) {
	t.Run("sec_cpt failure asks for fresh challenge values", func(t *testing.T) {
		api := newFakeAPI(t)
		api.nextState = failedBody("TASK", "runtime_failed", false)
		c := connect(t, testConfig(api), nil)

		res := c.call("skipcap_solve", `{
			"type":"akamai_web",
			"material":{
				"family":"sec_cpt",
				"sec_cpt_cookie":"seed~sig",
				"sec_cpt_challenge":{"token":"tok","timestamp":100,"nonce":"n","difficulty":10,"count":1}
			}
		}`)
		if !res.isError || res.errorAction() != actionFix {
			t.Fatalf("result: %+v", res)
		}
		mustContain(t, res.text, "single-use")
		if strings.Contains(res.text, "same arguments") {
			t.Errorf("one-shot akamai_web suggested repeating same arguments:\n%s", res.text)
		}
	})

	t.Run("stateless failure maps akamai codes cleanly", func(t *testing.T) {
		for _, tc := range []struct {
			status int
			code   string
			action string
			state  bool
		}{
			{422, "missing_akamai_params", actionFix, false},
			{422, "unsupported_flow_family", actionFix, false},
			{503, "akamai_not_configured", actionStop, false},
			{200, "akamai_error", actionFix, true},
			{200, "akamai_context_expired", actionFix, true},
			{200, "akamai_context_invalid", actionFix, true},
			{200, "akamai_script_unavailable", actionFix, true},
			{200, "runtime_failed", actionSameOnce, true},
			{200, "solver_deadline_exceeded", actionSameOnce, true},
		} {
			api := newFakeAPI(t)
			if tc.state {
				api.nextState = failedBody("TASK", tc.code, false)
			} else {
				api.submitReply = apiErrorReply(tc.status, tc.code, 0)
			}
			c := connect(t, testConfig(api), nil)
			res := c.call("skipcap_solve", `{"type":"akamai_web","page_url":"https://example.com/","material":{"family":"sensor_v3"}}`)
			if !res.isError || res.errorCode() != tc.code || res.errorAction() != tc.action {
				t.Errorf("%s: got %+v", tc.code, res)
			}
		}
	})
}

func TestListTypesIncludesAkamaiWeb(t *testing.T) {
	cfg := testConfig(nil)
	cfg.apiKey = ""
	c := connect(t, cfg, nil)
	res := c.call("skipcap_list_types", `{}`)
	if res.isError {
		t.Fatalf("list_types error: %s", res.text)
	}
	mustContain(t, res.text, "akamai_web", "status: available", "material (with family)")
}
