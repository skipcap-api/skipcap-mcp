# Changelog

## 0.4.1

Updated embedded Akamai Web documentation and `llms.txt` index.

- Refresh `docs/akamai.md`, error guidance (`solver_deadline_exceeded`,
  `unsupported_flow_family`), and `llms.txt` for `akamai_web`: document optional
  `misses` output, unified `material.script_units` across `context` steps,
  HTTP `200`/`428` challenge parsing, `Retry-After` handling on
  `ERROR_RATE_LIMIT`, and runnable `curl_cffi` Python examples while removing
  stale `sensor_v2` prose.

## 0.4.0

Akamai Web support and refreshed embedded documentation.

- Add `akamai_web` task type to `skipcap_solve` and `skipcap_list_types`,
  supporting `sensor_v2`, `sensor_v3`, `sbsd`, `interstitial`, and `sec_cpt`
  flows via client-supplied `material`, optional `accept_language`, and
  `cookies`.
- Add Akamai Web error guidance (`akamai_not_configured`,
  `missing_akamai_params`, `unsupported_flow_family`, `akamai_error`,
  `akamai_context_expired`, `akamai_context_invalid`,
  `akamai_script_unavailable`, `runtime_failed`, `solver_deadline_exceeded`),
  single-use guidance for `context` and `sec_cpt_challenge`, and redaction of
  sensitive Akamai cookies, scripts, `xhr_overrides`, `context`, and `sec_cpt`
  fields.
- Refresh embedded SkipCap documentation resources with the Akamai Web guide
  and error catalog.

## 0.3.1

Release pipeline, provenance, and manifest alignment.

- Publish npm packages via GitHub Actions OIDC Trusted Publishing with npm
  provenance attestations.
- Keep package and MCP Registry descriptions within the 100-character schema
  limit across `package.json`, `mcpb/manifest.json`, and `server.json`.

## 0.3.0

hCaptcha support and refreshed embedded documentation.

- Add `hcaptcha` task type to `skipcap_solve` and `skipcap_list_types` for
  checkbox, invisible, and Enterprise (`rqdata`) widgets, requiring `site_key`
  (UUID) and `page_url` with optional `proxy`, `is_invisible`, `rqdata`,
  `domain`, `user_agent`, and `fallback_to_actual_ua`.
- Return optional `resp_key` for Enterprise hCaptcha solutions.
- Add `hcaptcha_not_configured` error guidance and refresh embedded SkipCap
  documentation resources with the hCaptcha guide.

## 0.2.0

AWS WAF support and refreshed embedded documentation.

- Add `aws_waf` task type to `skipcap_solve` and `skipcap_list_types` for AWS WAF
  silent JS challenges and interactive CAPTCHAs (`aws-waf-token`), requiring
  `page_url` and `proxy` with optional `user_agent`, `key`, `iv`, `context`,
  `challenge_script`, and `captcha_script`.
- Add `invalid_params` and `aws_waf_not_configured` error guidance and refresh
  embedded SkipCap documentation resources with the AWS WAF guide.

## 0.1.3

Documentation fix.

- Place `--env` before `--transport stdio --scope user` in the Claude Code
  `claude mcp add` install snippet in `README.md` and embedded `docs/mcp.md`
  so the CLI parser does not treat the server name `skipcap` as an environment
  variable.

## 0.1.2

Bug fixes, packaging, and documentation updates.

- Treat HTTP `401` and `403` responses from `POST /api/submit` as refused
  requests (`charged: false`) so invalid or unpermitted API keys do not leave
  an unknown-outcome warning in `skipcap_balance` or consume the session task
  limit.
- Move platform-specific optional npm packages to the `@skipcap/mcp-*` scope
  (keeping the `skipcap-mcp` entrypoint package unchanged) so Windows
  (`win32-x64`) installs cleanly via `npx -y skipcap-mcp`.
- Refresh embedded SkipCap documentation resources with the Official SDKs
  section.

## 0.1.1

Release pipeline, packaging, and documentation updates.

- Keep GitHub Releases in draft until `.mcpb`, `server.json`, and updated
  `checksums.txt` are uploaded, then publish atomically.
- Make npm package publishing idempotent per version and tag prerelease
  versions (`vX.Y.Z-*`) under `next`.
- Upgrade GitHub Actions workflows to Node 24-compatible action majors.
- Guard signal forwarding in the npm launcher against exit-race errors and
  remove the redundant `skipcap-mcp-bin` entry from platform packages.
- Refresh embedded SkipCap docs, add explicit GitHub Releases links, and align
  `README.md` with the MCP documentation guide.
- Security, reliability, and comment hygiene improvements across the server.

## 0.1.0

First release.

- Stdio MCP server (`skipcap-mcp`) with five tools: `skipcap_solve`,
  `skipcap_get_result`, `skipcap_report`, `skipcap_balance`, and
  `skipcap_list_types`.
- Supports image, text, grid, reCAPTCHA v2/v3 (including Enterprise),
  Cloudflare Turnstile, and Cloudflare challenge page tasks.
- Embedded SkipCap documentation resources starting at
  `skipcap://docs/llms.txt` and `skipcap://capabilities.json`.
- Session-scoped task limit (`SKIPCAP_MAX_TASKS`, default `100`, `0` for
  unlimited), configurable wait window (`SKIPCAP_WAIT_SECONDS`, default `45`),
  and configurable API endpoint (`SKIPCAP_BASE_URL`).
- API key is read only from `SKIPCAP_API_KEY` and redacted from tool results.
- Idempotency keys are tracked against the calendar clock across sleeps so
  expired repeats return `repeat_may_charge` instead of risking a duplicate
  paid task.
