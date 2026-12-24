# Changelog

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
