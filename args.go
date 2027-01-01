package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	skipcap "github.com/skipcap-api/skipcap-go"
)

// flexInt accepts 4 and "4" because callers sometimes send integers as strings.
// set distinguishes an explicit 0 from a missing field; "" and null count as missing.
type flexInt struct {
	n   int
	set bool
}

func (v *flexInt) UnmarshalJSON(data []byte) error {
	text := strings.Trim(strings.TrimSpace(string(data)), `"`)
	if text == "" || text == "null" {
		*v = flexInt{}
		return nil
	}
	n, err := strconv.Atoi(text)
	if err != nil {
		return errors.New("not a whole number")
	}
	*v = flexInt{n: n, set: true}
	return nil
}

// MarshalJSON keeps rows and cols in the fingerprint of a call.
func (v flexInt) MarshalJSON() ([]byte, error) {
	if !v.set {
		return []byte("null"), nil
	}
	return []byte(strconv.Itoa(v.n)), nil
}

type proxyArgs struct {
	Type     string  `json:"type"`
	Host     string  `json:"host"`
	Port     flexInt `json:"port"`
	Login    string  `json:"login"`
	Password string  `json:"password"`
}

type solveArgs struct {
	Type               string            `json:"type"`
	SiteKey            string            `json:"site_key"`
	PageURL            string            `json:"page_url"`
	Action             string            `json:"action"`
	Data               string            `json:"data"`
	PageData           string            `json:"page_data"`
	Key                string            `json:"key"`
	IV                 string            `json:"iv"`
	Context            string            `json:"context"`
	ChallengeScript    string            `json:"challenge_script"`
	CaptchaScript      string            `json:"captcha_script"`
	IsInvisible        bool              `json:"is_invisible"`
	RqData             string            `json:"rqdata"`
	Domain             string            `json:"domain"`
	FallbackToActualUA *bool             `json:"fallback_to_actual_ua"`
	UserAgent          string            `json:"user_agent"`
	AcceptLanguage     string            `json:"accept_language,omitempty"`
	Cookies            map[string]string `json:"cookies,omitempty"`
	Material           json.RawMessage   `json:"material,omitempty"`
	Proxy              json.RawMessage   `json:"proxy"`
	ImagePath          string            `json:"image_path"`
	ImageURL           string            `json:"image_url"`
	ImageBase64        string            `json:"image_base64"`
	Instructions       string            `json:"instructions"`
	Rows               flexInt           `json:"rows"`
	Cols               flexInt           `json:"cols"`
	Text               string            `json:"text"`
	CaseSensitive      bool              `json:"case_sensitive"`
	NewTaskOK          bool              `json:"new_task_ok"`
}

var solveFields = []string{
	"type", "site_key", "page_url", "action", "data", "page_data",
	"key", "iv", "context", "challenge_script", "captcha_script",
	"is_invisible", "rqdata", "domain", "fallback_to_actual_ua",
	"user_agent", "accept_language", "cookies", "material", "proxy",
	"image_path", "image_url", "image_base64", "instructions", "rows", "cols", "text", "case_sensitive",
	"new_task_ok",
}

var captchaTypes = []string{"recaptcha_v2", "recaptcha_v3", "turnstile", "aws_waf", "hcaptcha", "akamai_web", "image", "grid", "text"}

// fieldTypes maps each optional field to the CAPTCHA types that accept it.
var fieldTypes = map[string][]string{
	"site_key":              {"recaptcha_v2", "recaptcha_v3", "turnstile", "hcaptcha"},
	"page_url":              {"recaptcha_v2", "recaptcha_v3", "turnstile", "aws_waf", "hcaptcha", "akamai_web"},
	"action":                {"recaptcha_v3", "turnstile"},
	"data":                  {"turnstile"},
	"page_data":             {"turnstile"},
	"key":                   {"aws_waf"},
	"iv":                    {"aws_waf"},
	"context":               {"aws_waf"},
	"challenge_script":      {"aws_waf"},
	"captcha_script":        {"aws_waf"},
	"is_invisible":          {"hcaptcha"},
	"rqdata":                {"hcaptcha"},
	"domain":                {"hcaptcha"},
	"fallback_to_actual_ua": {"hcaptcha"},
	"user_agent":            {"turnstile", "aws_waf", "hcaptcha", "akamai_web"},
	"accept_language":       {"akamai_web"},
	"cookies":               {"akamai_web"},
	"material":              {"akamai_web"},
	"proxy":                 {"recaptcha_v2", "turnstile", "aws_waf", "hcaptcha"},
	"image_path":            {"image", "grid"},
	"image_url":             {"image", "grid"},
	"image_base64":          {"image", "grid"},
	"instructions":          {"image", "grid", "text"},
	"rows":                  {"grid"},
	"cols":                  {"grid"},
	"text":                  {"text"},
	"case_sensitive":        {"image"},
}

func parseSolveArgs(raw json.RawMessage) (solveArgs, *toolError) {
	var args solveArgs
	if problem := decodeStrict(raw, func(d *json.Decoder) error { return d.Decode(&args) }, solveFields...); problem != nil {
		return args, problem
	}
	trim := []*string{&args.Type, &args.SiteKey, &args.PageURL, &args.Action, &args.Data, &args.PageData,
		&args.Key, &args.IV, &args.Context, &args.ChallengeScript, &args.CaptchaScript,
		&args.RqData, &args.Domain,
		&args.UserAgent, &args.AcceptLanguage, &args.ImagePath, &args.ImageURL, &args.Instructions, &args.Text}
	for _, field := range trim {
		*field = strings.TrimSpace(*field)
	}
	args.Type = strings.ToLower(args.Type)
	return args, nil
}

// given returns the names of the fields that carry a value; an empty string
// counts as not given.
func (a solveArgs) given() []string {
	values := map[string]bool{
		"site_key":              a.SiteKey != "",
		"page_url":              a.PageURL != "",
		"action":                a.Action != "",
		"data":                  a.Data != "",
		"page_data":             a.PageData != "",
		"key":                   a.Key != "",
		"iv":                    a.IV != "",
		"context":               a.Context != "",
		"challenge_script":      a.ChallengeScript != "",
		"captcha_script":        a.CaptchaScript != "",
		"is_invisible":          a.IsInvisible,
		"rqdata":                a.RqData != "",
		"domain":                a.Domain != "",
		"fallback_to_actual_ua": a.FallbackToActualUA != nil,
		"user_agent":            a.UserAgent != "",
		"accept_language":       a.AcceptLanguage != "",
		"cookies":               len(cleanCookies(a.Cookies)) > 0,
		"material":              hasRawObject(a.Material),
		"proxy":                 hasProxy(a.Proxy),
		"image_path":            a.ImagePath != "",
		"image_url":             a.ImageURL != "",
		"image_base64":          strings.TrimSpace(a.ImageBase64) != "",
		"instructions":          a.Instructions != "",
		"rows":                  a.Rows.set,
		"cols":                  a.Cols.set,
		"text":                  a.Text != "",
		"case_sensitive":        a.CaseSensitive,
	}
	var names []string
	for _, name := range solveFields {
		if values[name] {
			names = append(names, name)
		}
	}
	return names
}

func hasRawObject(raw json.RawMessage) bool {
	text := strings.TrimSpace(string(raw))
	return text != "" && text != "null" && text != "{}" && text != `""`
}

func hasProxy(raw json.RawMessage) bool { return hasRawObject(raw) }

func cleanCookies(in map[string]string) map[string]string {
	var out map[string]string
	for k, v := range in {
		trimmed := strings.TrimSpace(k)
		if trimmed == "" {
			continue
		}
		if out == nil {
			out = make(map[string]string, len(in))
		}
		out[trimmed] = v
	}
	return out
}

var required = map[string][]string{
	"recaptcha_v2": {"site_key", "page_url"},
	"recaptcha_v3": {"site_key", "page_url", "action"},
	"turnstile":    {"site_key", "page_url"},
	"aws_waf":      {"page_url", "proxy"},
	"hcaptcha":     {"site_key", "page_url"},
	"akamai_web":   {"material"},
	"grid":         {"instructions"},
	"text":         {"text"},
}

// validate checks the fields for the requested type before creating a task.
func (a solveArgs) validate() *toolError {
	if a.Type == "" {
		return errArguments("type is missing; pass one of " + fieldList(captchaTypes) + ".")
	}
	if !slices.Contains(captchaTypes, a.Type) {
		return errArguments(`type "` + a.Type + `" is not one of ` + fieldList(captchaTypes) + ". A widget of another vendor cannot be solved.")
	}
	given := a.given()
	for _, name := range given {
		if !slices.Contains(fieldTypes[name], a.Type) {
			return errArguments(name + " is a field of " + fieldList(fieldTypes[name]) + ", not of " + a.Type + "; leave it out.")
		}
	}
	var missing []string
	for _, name := range required[a.Type] {
		if !slices.Contains(given, name) {
			missing = append(missing, name)
		}
	}
	if len(missing) > 0 {
		return errArguments(a.Type + " needs " + fieldList(missing) + ".")
	}
	if a.Type == "image" || a.Type == "grid" {
		images := 0
		for _, name := range []string{"image_path", "image_url", "image_base64"} {
			if slices.Contains(given, name) {
				images++
			}
		}
		if images != 1 {
			return errArguments(a.Type + " needs exactly one of image_path, image_url and image_base64.")
		}
	}
	if utf8.RuneCountInString(a.Instructions) > 140 {
		return errArguments("instructions are longer than 140 characters.")
	}
	if (a.Rows.set && a.Rows.n < 1) || (a.Cols.set && a.Cols.n < 1) {
		return errArguments("rows and cols must be 1 or more; leave them out if you do not know them.")
	}
	if a.PageURL != "" && !isHTTPURL(a.PageURL) {
		return errArguments("page_url must be the full address of the page, starting with https:// or http:// and a host without userinfo.")
	}
	hasKey, hasIV, hasCtx := a.Key != "", a.IV != "", a.Context != ""
	if (hasKey || hasIV || hasCtx) && !(hasKey && hasIV && hasCtx) {
		return errArguments("key, iv and context go together: pass all three or leave all three out.")
	}
	for _, script := range []struct {
		name, value string
	}{
		{"challenge_script", a.ChallengeScript},
		{"captcha_script", a.CaptchaScript},
	} {
		if script.value != "" && !isHTTPURL(script.value) {
			return errArguments(script.name + " must be a full http:// or https:// URL with a host and no userinfo.")
		}
	}
	if a.Type == "akamai_web" {
		mat, err := a.akamaiMaterial()
		if err != nil {
			return err
		}
		if mat.Family != skipcap.AkamaiFamilySecCpt && a.PageURL == "" {
			return errArguments("akamai_web needs page_url for " + mat.Family + ".")
		}
	}
	if _, err := a.proxy(); err != nil {
		return err
	}
	return checkSiteKey(a.Type, a.SiteKey)
}

func isHTTPURL(raw string) bool {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" || u.User != nil {
		return false
	}
	// Reject explicit empty ports (such as "https://example.com:/") consistently with backend validation.
	if u.Port() == "" && u.Host != u.Hostname() && !strings.EqualFold(u.Host, "["+u.Hostname()+"]") {
		return false
	}
	return true
}

type akamaiScriptUnitArgs struct {
	Src  string `json:"src"`
	Code string `json:"code"`
}

type akamaiXhrOverrideArgs struct {
	URLContains string  `json:"url_contains"`
	Status      flexInt `json:"status"`
	Body        string  `json:"body"`
	ContentType string  `json:"content_type"`
}

type akamaiSecCptChallengeArgs struct {
	Token       string   `json:"token"`
	Timestamp   flexInt  `json:"timestamp"`
	Nonce       string   `json:"nonce"`
	Difficulty  flexInt  `json:"difficulty"`
	Count       flexInt  `json:"count"`
	TimeoutMs   *flexInt `json:"timeout_ms"`
	DurationSec *flexInt `json:"duration_sec"`
	CPU         *bool    `json:"cpu"`
}

type akamaiMaterialArgs struct {
	Family            string                     `json:"family"`
	Profile           string                     `json:"profile"`
	ScriptURL         string                     `json:"script_url"`
	ClientIP          string                     `json:"client_ip"`
	Abck              *string                    `json:"abck"`
	Bmsz              *string                    `json:"bmsz"`
	SbsdO             *string                    `json:"sbsd_o"`
	UUID              *string                    `json:"uuid"`
	Script            string                     `json:"script"`
	ScriptHash        string                     `json:"script_hash"`
	Context           string                     `json:"context"`
	ScriptUnits       []akamaiScriptUnitArgs     `json:"script_units"`
	XhrOverrides      []akamaiXhrOverrideArgs    `json:"xhr_overrides"`
	SecCptChallenge   *akamaiSecCptChallengeArgs `json:"sec_cpt_challenge"`
	SecCptCookie      string                     `json:"sec_cpt_cookie"`
	TimerTicks        *flexInt                   `json:"timer_ticks"`
	MouseRounds       *flexInt                   `json:"mouse_rounds"`
	InteractionRounds *flexInt                   `json:"interaction_rounds"`
	CaptureAuxXHR     *bool                      `json:"capture_aux_xhr"`
	EmitJudgeProbe    *bool                      `json:"emit_judge_probe"`
}

var akamaiFamilies = []string{
	skipcap.AkamaiFamilySensorV2,
	skipcap.AkamaiFamilySensorV3,
	skipcap.AkamaiFamilySBSD,
	skipcap.AkamaiFamilyInterstitial,
	skipcap.AkamaiFamilySecCpt,
}

func (a solveArgs) akamaiMaterial() (*skipcap.AkamaiMaterial, *toolError) {
	if !hasRawObject(a.Material) {
		return nil, nil
	}
	var m akamaiMaterialArgs
	decoder := json.NewDecoder(bytes.NewReader(a.Material))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&m); err != nil {
		return nil, errArguments("material must be a valid JSON object matching the akamai_web schema.")
	}
	if trailing := decoder.Decode(&struct{}{}); trailing == nil || trailing.Error() != "EOF" {
		return nil, errArguments("material must be a single JSON object.")
	}
	family := strings.ToLower(strings.TrimSpace(m.Family))
	if family == "" {
		return nil, errArguments("material.family is missing.")
	}
	if !slices.Contains(akamaiFamilies, family) {
		return nil, errArguments("material.family must be sensor_v2, sensor_v3, sbsd, interstitial or sec_cpt.")
	}
	scriptURL := strings.TrimSpace(m.ScriptURL)
	if scriptURL != "" && !isHTTPURL(scriptURL) {
		return nil, errArguments("material.script_url must be a full http:// or https:// URL with a host and no userinfo.")
	}
	mat := &skipcap.AkamaiMaterial{
		Family:         family,
		Profile:        strings.TrimSpace(m.Profile),
		ScriptURL:      scriptURL,
		ClientIP:       strings.TrimSpace(m.ClientIP),
		Abck:           m.Abck,
		Bmsz:           m.Bmsz,
		SbsdO:          m.SbsdO,
		UUID:           m.UUID,
		Script:         m.Script,
		ScriptHash:     strings.TrimSpace(m.ScriptHash),
		Context:        strings.TrimSpace(m.Context),
		SecCptCookie:   strings.TrimSpace(m.SecCptCookie),
		CaptureAuxXHR:  m.CaptureAuxXHR,
		EmitJudgeProbe: m.EmitJudgeProbe,
	}
	for _, field := range []struct {
		name string
		in   *flexInt
		dst  **int
	}{
		{"timer_ticks", m.TimerTicks, &mat.TimerTicks},
		{"mouse_rounds", m.MouseRounds, &mat.MouseRounds},
		{"interaction_rounds", m.InteractionRounds, &mat.InteractionRounds},
	} {
		if field.in != nil && field.in.set {
			if field.in.n < 0 {
				return nil, errArguments("material." + field.name + " must be 0 or more.")
			}
			v := field.in.n
			*field.dst = &v
		}
	}
	if len(m.ScriptUnits) > 32 {
		return nil, errArguments("material.script_units allows at most 32 entries.")
	}
	for _, u := range m.ScriptUnits {
		src := strings.TrimSpace(u.Src)
		if strings.TrimSpace(u.Code) == "" {
			return nil, errArguments("material.script_units entries require non-empty code.")
		}
		mat.ScriptUnits = append(mat.ScriptUnits, skipcap.AkamaiScriptUnit{Src: src, Code: u.Code})
	}
	if len(m.XhrOverrides) > 32 {
		return nil, errArguments("material.xhr_overrides allows at most 32 entries.")
	}
	for _, ov := range m.XhrOverrides {
		urlContains := strings.TrimSpace(ov.URLContains)
		if urlContains == "" {
			return nil, errArguments("material.xhr_overrides entries require url_contains.")
		}
		if !ov.Status.set || ov.Status.n < 100 || ov.Status.n > 599 {
			return nil, errArguments("material.xhr_overrides[].status must be from 100 to 599.")
		}
		mat.XhrOverrides = append(mat.XhrOverrides, skipcap.AkamaiXhrOverride{
			URLContains: urlContains,
			Status:      ov.Status.n,
			Body:        ov.Body,
			ContentType: strings.TrimSpace(ov.ContentType),
		})
	}
	if ch := m.SecCptChallenge; ch != nil {
		token := strings.TrimSpace(ch.Token)
		nonce := strings.TrimSpace(ch.Nonce)
		if token == "" || nonce == "" {
			return nil, errArguments("material.sec_cpt_challenge requires token and nonce.")
		}
		if !ch.Timestamp.set || ch.Timestamp.n < 1 {
			return nil, errArguments("material.sec_cpt_challenge.timestamp must be positive.")
		}
		if !ch.Difficulty.set || ch.Difficulty.n < 1 || ch.Difficulty.n > 50000 {
			return nil, errArguments("material.sec_cpt_challenge.difficulty must be from 1 to 50000.")
		}
		if !ch.Count.set || ch.Count.n < 1 || ch.Count.n > 4 {
			return nil, errArguments("material.sec_cpt_challenge.count must be from 1 to 4.")
		}
		if ch.CPU != nil && *ch.CPU {
			return nil, errArguments("material.sec_cpt_challenge.cpu must be omitted or false.")
		}
		challenge := &skipcap.AkamaiSecCptChallenge{
			Token:      token,
			Timestamp:  int64(ch.Timestamp.n),
			Nonce:      nonce,
			Difficulty: ch.Difficulty.n,
			Count:      ch.Count.n,
			CPU:        ch.CPU,
		}
		if ch.TimeoutMs != nil && ch.TimeoutMs.set {
			if ch.TimeoutMs.n < 0 || ch.TimeoutMs.n > 5000 {
				return nil, errArguments("material.sec_cpt_challenge.timeout_ms must be from 0 to 5000.")
			}
			v := ch.TimeoutMs.n
			challenge.TimeoutMs = &v
		}
		if ch.DurationSec != nil && ch.DurationSec.set {
			if ch.DurationSec.n < 0 || ch.DurationSec.n > 30 {
				return nil, errArguments("material.sec_cpt_challenge.duration_sec must be from 0 to 30.")
			}
			v := ch.DurationSec.n
			challenge.DurationSec = &v
		}
		mat.SecCptChallenge = challenge
	}
	if family == skipcap.AkamaiFamilySecCpt && (mat.SecCptChallenge == nil || mat.SecCptCookie == "") {
		return nil, errArguments("akamai_web sec_cpt requires material.sec_cpt_challenge and material.sec_cpt_cookie.")
	}
	return mat, nil
}

func (a solveArgs) proxy() (*skipcap.TaskProxy, *toolError) {
	if !hasProxy(a.Proxy) {
		return nil, nil
	}
	var p proxyArgs
	decoder := json.NewDecoder(bytes.NewReader(a.Proxy))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&p) != nil {
		return nil, errArguments(`proxy must be an object {"type", "host", "port", "login", "password"}, not a URL string; split socks5://login:password@host:port into these fields.`)
	}
	p.Type = strings.ToLower(strings.TrimSpace(p.Type))
	switch {
	case !slices.Contains([]string{"http", "https", "socks4", "socks5"}, p.Type):
		return nil, errArguments("proxy.type must be http, https, socks4 or socks5.")
	case strings.TrimSpace(p.Host) == "":
		return nil, errArguments("proxy.host is missing.")
	case p.Port.n < 1 || p.Port.n > 65535:
		return nil, errArguments("proxy.port must be from 1 to 65535.")
	case (p.Login == "") != (p.Password == ""):
		return nil, errArguments("proxy.login and proxy.password go together: pass both or neither.")
	}
	return &skipcap.TaskProxy{Type: p.Type, Host: strings.TrimSpace(p.Host), Port: p.Port.n, Login: p.Login, Password: p.Password}, nil
}

var uuidKey = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

// checkSiteKey rejects a widget from another vendor or mismatched type before creating a task.
func checkSiteKey(captchaType, key string) *toolError {
	if key == "" {
		return nil
	}
	isUUID := uuidKey.MatchString(key)
	if captchaType == "hcaptcha" && !isUUID {
		turnstileKey := len(key) >= 2 && strings.Contains("0123", key[:1]) && key[1] == 'x'
		if turnstileKey {
			return errOtherKind("Cloudflare Turnstile", "turnstile")
		}
		if strings.HasPrefix(key, "6L") {
			return errOtherKind("reCAPTCHA", "recaptcha_v2 or recaptcha_v3")
		}
		return errArguments("hcaptcha site_key must be a 36-character UUID copied from data-sitekey.")
	}
	if isUUID && captchaType != "hcaptcha" {
		return errOtherKind("hCaptcha", "hcaptcha")
	}
	turnstileKey := len(key) >= 2 && strings.Contains("0123", key[:1]) && key[1] == 'x'
	if turnstileKey && len(key) == 2 {
		return errArguments(`site_key "` + key + `" is cut short; copy the whole data-sitekey value from the page.`)
	}
	switch {
	case turnstileKey && strings.HasPrefix(captchaType, "recaptcha"):
		return errOtherKind("Cloudflare Turnstile", "turnstile")
	case strings.HasPrefix(key, "6L") && captchaType == "turnstile":
		return errOtherKind("reCAPTCHA", "recaptcha_v2 or recaptcha_v3")
	}
	return nil
}
