package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSiteKeyCheckBeforeAPaidTask(t *testing.T) {
	api := newFakeAPI(t)
	c := connect(t, testConfig(api), nil)
	cases := []struct {
		args, next string
	}{
		{`{"type":"recaptcha_v2","site_key":"a5f74b19-9e45-40e0-b45d-47ff91b7a6c2","page_url":"https://example.com/"}`, "call skipcap_solve with type hcaptcha."},
		{`{"type":"turnstile","site_key":" A5F74B19-9E45-40E0-B45D-47FF91B7A6C2 ","page_url":"https://example.com/"}`, "call skipcap_solve with type hcaptcha."},
		{`{"type":"hcaptcha","site_key":"6LeIxAcTAAAAAJcZVRqyHh71UMIEGNQ_MXjiZKhI","page_url":"https://example.com/"}`, "call skipcap_solve with type recaptcha_v2 or recaptcha_v3."},
		{`{"type":"hcaptcha","site_key":"0x4AAAAAAAtest","page_url":"https://example.com/"}`, "call skipcap_solve with type turnstile."},
		{`{"type":"recaptcha_v3","site_key":"0x4AAAAAAAtest","page_url":"https://example.com/","action":"login"}`, "call skipcap_solve with type turnstile."},
		{`{"type":"recaptcha_v2","site_key":"1x00000000000000000000AA","page_url":"https://example.com/"}`, "call skipcap_solve with type turnstile."},
		{`{"type":"turnstile","site_key":"6LeIxAcTAAAAAJcZVRqyHh71UMIEGNQ_MXjiZKhI","page_url":"https://example.com/"}`, "call skipcap_solve with type recaptcha_v2 or recaptcha_v3."},
	}
	for _, tc := range cases {
		res := c.call("skipcap_solve", tc.args)
		if !res.isError || res.errorCode() != "site_key_mismatch" {
			t.Errorf("%s: %+v", tc.args, res)
			continue
		}
		mustContain(t, res.text, "no task was created and nothing was charged", tc.next)
	}
	if api.submitCount() != 0 {
		t.Errorf("%d tasks for keys of other widgets", api.submitCount())
	}
}

func TestArgumentChecks(t *testing.T) {
	api := newFakeAPI(t)
	c := connect(t, testConfig(api), nil)
	dir := t.TempDir()
	notPicture := filepath.Join(dir, "page.html")
	if err := os.WriteFile(notPicture, []byte("<html>"), 0o600); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		args, code, part string
	}{
		{`{}`, "invalid_arguments", "type is missing"},
		{`{"type":"funcaptcha","site_key":"x","page_url":"https://example.com/"}`, "invalid_arguments", "is not one of"},
		{`{"type":"hcaptcha","site_key":"not-a-uuid","page_url":"https://example.com/"}`, "invalid_arguments", "36-character UUID"},
		{`{"type":"recaptcha_v2","site_key":"6Lx"}`, "invalid_arguments", "recaptcha_v2 needs page_url."},
		{`{"type":"recaptcha_v3","site_key":"6Lx","page_url":"https://example.com/"}`, "invalid_arguments", "recaptcha_v3 needs action."},
		{`{"type":"recaptcha_v2","site_key":"6Lx","page_url":"example.com/login"}`, "invalid_arguments", "page_url must be the full address"},
		{`{"type":"recaptcha_v2","site_key":"6Lx","page_url":"https://example.com/","user_agent":"Mozilla/5.0"}`, "invalid_arguments", "user_agent is a field of turnstile, aws_waf, hcaptcha and akamai_web, not of recaptcha_v2"},
		{`{"type":"recaptcha_v3","site_key":"6Lx","page_url":"https://e.com/","action":"a","proxy":{"type":"http","host":"p.example.com","port":80}}`, "invalid_arguments", "proxy is a field of recaptcha_v2, turnstile, aws_waf and hcaptcha"},
		{`{"type":"image","image_path":"/a.png","image_url":"https://e.com/a.png"}`, "invalid_arguments", "exactly one of image_path, image_url and image_base64"},
		{`{"type":"grid","image_path":"/a.png"}`, "invalid_arguments", "grid needs instructions."},
		{`{"type":"turnstile","sitekey":"0x4A","page_url":"https://example.com/"}`, "invalid_arguments", `unknown argument "sitekey"`},
		{`{"type":"turnstile","site_key":"0x4A","page_url":"https://e.com/","proxy":"socks5://u:p@h.example.com:1080"}`, "invalid_arguments", "not a URL string"},
		{`{"type":"turnstile","site_key":"0x4A","page_url":"https://e.com/","proxy":{"type":"socks5","host":"h.example.com","port":1080,"login":"u"}}`, "invalid_arguments", "login and proxy.password go together"},
		{`{"type":"image","image_path":"no-such-file.png"}`, "image_not_found", "no file at /"},
		{`{"type":"image","image_path":"` + notPicture + `"}`, "image_format", "not a PNG, JPEG or GIF"},
		{`{"type":"image","image_base64":"data:image/png;base64,iVBORw0KGgo..."}`, "invalid_arguments", "never shortened"},
		{`{"type":"text","text":"q","instructions":"` + strings.Repeat("a", 141) + `"}`, "invalid_arguments", "longer than 140"},
	}
	for _, tc := range cases {
		res := c.call("skipcap_solve", tc.args)
		if !res.isError || res.errorCode() != tc.code {
			t.Errorf("%s: %+v", tc.args, res)
			continue
		}
		mustContain(t, res.text, tc.part, "Next: ")
	}
	if api.submitCount() != 0 {
		t.Errorf("%d tasks from wrong arguments", api.submitCount())
	}
}

func TestWeakAgentHabitsAreAccepted(t *testing.T) {
	api := newFakeAPI(t)
	api.nextState = completedBody("TASK", "click:1/4", true)
	c := connect(t, testConfig(api), nil)
	path := writePNG(t)

	res := c.call("skipcap_solve", `{"type":"grid","image_path":"`+path+`","instructions":"Select all buses","rows":"4","cols":4,"user_agent":"","proxy":{},"site_key":""}`)
	if res.isError {
		t.Fatal(res.text)
	}
	var options struct {
		Rows int `json:"rows"`
		Cols int `json:"cols"`
	}
	_ = json.Unmarshal(api.lastSubmit()["options"], &options)
	if options.Rows != 4 || options.Cols != 4 {
		t.Errorf("options %+v", options)
	}
	mustContain(t, res.text, "click:none means no tile matches")
}

func TestProxyIsSentAsObject(t *testing.T) {
	api := newFakeAPI(t)
	api.nextState = completedBody("TASK", "tok", true)
	c := connect(t, testConfig(api), nil)
	res := c.call("skipcap_solve", `{"type":"turnstile","site_key":"0x4A","page_url":"https://e.com/","proxy":{"type":"SOCKS5","host":"h.example.com","port":"1080","login":"u","password":"secret-pass"}}`)
	if res.isError {
		t.Fatal(res.text)
	}
	var options struct {
		Proxy struct {
			Type     string `json:"type"`
			Port     int    `json:"port"`
			Password string `json:"password"`
		} `json:"proxy"`
	}
	_ = json.Unmarshal(api.lastSubmit()["options"], &options)
	if options.Proxy.Type != "socks5" || options.Proxy.Port != 1080 || options.Proxy.Password != "secret-pass" {
		t.Errorf("proxy %+v", options.Proxy)
	}
	if strings.Contains(res.text, "secret-pass") {
		t.Error("the proxy password is in the answer")
	}
}

func TestConfig(t *testing.T) {
	env := func(values map[string]string) func(string) string {
		return func(name string) string { return values[name] }
	}
	cfg, err := loadConfig(env(nil))
	if err != nil || cfg.maxTasks != 100 || cfg.window.Seconds() != 45 || cfg.baseURL != defaultBaseURL {
		t.Errorf("defaults: %+v %v", cfg, err)
	}
	for _, bad := range []map[string]string{
		{"SKIPCAP_MAX_TASKS": "-1"},
		{"SKIPCAP_MAX_TASKS": "many"},
		{"SKIPCAP_WAIT_SECONDS": "9"},
		{"SKIPCAP_WAIT_SECONDS": "281"},
		{"SKIPCAP_BASE_URL": "ftp://x"},
	} {
		if _, err := loadConfig(env(bad)); err == nil {
			t.Errorf("%v accepted", bad)
		}
	}
	cfg, _ = loadConfig(env(map[string]string{"SKIPCAP_MAX_TASKS": "0", "SKIPCAP_WAIT_SECONDS": "50"}))
	if cfg.maxTasks != 0 || cfg.window.Seconds() != 50 {
		t.Errorf("%+v", cfg)
	}
}
