# Changelog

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
