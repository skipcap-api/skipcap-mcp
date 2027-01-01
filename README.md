# skipcap-mcp

The SkipCap MCP server lets an AI agent solve CAPTCHAs: reCAPTCHA v2 and v3 (also Enterprise), Cloudflare
Turnstile and the full-page Cloudflare check, AWS WAF token checks, hCaptcha (including invisible and Enterprise), Akamai Web, text in images, tile grids and text questions. It runs on your
computer over stdio and uses your SkipCap API key.

## Tools

| Tool | What it does | Paid |
|---|---|---|
| `skipcap_solve` | Solves one CAPTCHA and returns the answer, or a `task_id` if the answer is not ready within the wait | yes, at most one task per call: none when it gets the task of the same CAPTCHA already sent |
| `skipcap_get_result` | Waits for the answer of a task by its `task_id` | no |
| `skipcap_report` | Tells SkipCap whether an answer worked on the site (`good` or `bad`) within five minutes after solving | no |
| `skipcap_balance` | Shows the account balance in US dollars, what this session has spent and its task limit; if the balance cannot be read, the link to the SkipCap dashboard instead | no |
| `skipcap_list_types` | Lists the CAPTCHA types, the fields each needs and where to find them on a page | no, works without a key |

The SkipCap documentation for agents is available as MCP resources, starting with `skipcap://docs/llms.txt`.

## Settings

| Variable | Default | Meaning |
|---|---|---|
| `SKIPCAP_API_KEY` | — | Your API key from the SkipCap dashboard. Without it `skipcap_list_types`, the resources and `skipcap_balance` (session counters only) work; the key is needed to solve, report and read the account balance |
| `SKIPCAP_MAX_TASKS` | `100` | Tasks one server run may send; `0` for no limit |
| `SKIPCAP_WAIT_SECONDS` | `45` | How long one `skipcap_solve` or `skipcap_get_result` call waits for the answer, 10 to 280 |
| `SKIPCAP_BASE_URL` | `https://api.skipcap.io` | Address of the API; HTTPS is required except for localhost |

The key is read only from the environment: it is never a tool argument and never appears in answers or logs.
The default wait of 45 s fits clients that stop a tool call after 60 s.

## Connect

The recommended way on macOS, Linux and Windows is `npx -y skipcap-mcp` (requires Node.js 18 or newer).

Claude Code:

```sh
claude mcp add --env SKIPCAP_API_KEY=YOUR_API_KEY --transport stdio --scope user skipcap -- npx -y skipcap-mcp
```

Codex:

```sh
codex mcp add skipcap --env SKIPCAP_API_KEY=YOUR_API_KEY -- npx -y skipcap-mcp
```

Any other MCP client: add a stdio server with the command `npx`, arguments `["-y", "skipcap-mcp"]`, and the environment variable `SKIPCAP_API_KEY`.

Prebuilt binaries for macOS, Linux and Windows (with `checksums.txt` and the `.mcpb` bundle for Claude Desktop) are published on [GitHub Releases](https://github.com/skipcap-api/skipcap-mcp/releases). In Claude Desktop, double-click `skipcap-mcp.mcpb` and enter your API key in the prompt. If you run a downloaded binary directly, pass its path in place of `npx -y skipcap-mcp`.

## Build

Go 1.26 or newer:

```sh
go build -o skipcap-mcp .
go test ./...
```

## License

MIT
