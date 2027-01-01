# Connect SkipCap to Claude, Cursor and Codex

Give your AI agent five SkipCap MCP tools so it can solve CAPTCHAs on its own while working through pages.

## What you need

- A SkipCap API key from the [dashboard](https://skipcap.io/en/dashboard) ([sign in](https://skipcap.io/en/sign-in) with Google if you do not have one yet).
- Node.js 18 or newer to run the server through `npx`, or a downloaded `skipcap-mcp` binary from [GitHub Releases](https://github.com/skipcap-api/skipcap-mcp/releases).

## Install in your client

Pick your MCP client below and replace `YOUR_API_KEY` with your key from the [dashboard](https://skipcap.io/en/dashboard).

### Claude Code

Adds the `skipcap` server to your user profile in Claude Code over stdio.

```sh
claude mcp add --env SKIPCAP_API_KEY=YOUR_API_KEY --transport stdio --scope user skipcap -- npx -y skipcap-mcp
```

### Codex

Save to `~/.codex/config.toml`, or register the same server from the terminal:

```toml
[mcp_servers.skipcap]
command = "npx"
args = ["-y", "skipcap-mcp"]

[mcp_servers.skipcap.env]
SKIPCAP_API_KEY = "YOUR_API_KEY"
```

```sh
codex mcp add skipcap --env SKIPCAP_API_KEY=YOUR_API_KEY -- npx -y skipcap-mcp
```

### Cursor

Add to `~/.cursor/mcp.json` and restart Cursor.

```json
{
  "mcpServers": {
    "skipcap": {
      "command": "npx",
      "args": ["-y", "skipcap-mcp"],
      "env": {
        "SKIPCAP_API_KEY": "YOUR_API_KEY"
      }
    }
  }
}
```

### Claude Desktop

Save to `claude_desktop_config.json` (`~/Library/Application Support/Claude/` on macOS, `%APPDATA%\Claude\` on Windows), or double-click `skipcap-mcp.mcpb` from [GitHub Releases](https://github.com/skipcap-api/skipcap-mcp/releases) and enter your key in the prompt.

```json
{
  "mcpServers": {
    "skipcap": {
      "command": "npx",
      "args": ["-y", "skipcap-mcp"],
      "env": {
        "SKIPCAP_API_KEY": "YOUR_API_KEY"
      }
    }
  }
}
```

### VS Code

Add to `.vscode/mcp.json`. VS Code asks for your key once and stores it as a secret input.

```json
{
  "inputs": [
    {
      "type": "promptString",
      "id": "skipcap-key",
      "description": "SkipCap API key",
      "password": true
    }
  ],
  "servers": {
    "skipcap": {
      "type": "stdio",
      "command": "npx",
      "args": ["-y", "skipcap-mcp"],
      "env": {
        "SKIPCAP_API_KEY": "${input:skipcap-key}"
      }
    }
  }
}
```

Using a downloaded binary instead of `npx`: set `command` to the full path of `skipcap-mcp` and omit `args`. Verify the archive against `checksums.txt` from [GitHub Releases](https://github.com/skipcap-api/skipcap-mcp/releases).

## Five MCP tools

Once connected, the server exposes five tools in a fixed order so agents can solve, wait, report, and inspect types without writing HTTP code.

- `skipcap_solve`: Solve one CAPTCHA (`recaptcha_v2`, `recaptcha_v3` including Enterprise, `turnstile` including the full-page Cloudflare check, `aws_waf` token check, `hcaptcha` including invisible and Enterprise, `akamai_web`, `image`, `grid`, or `text`) and wait for the answer or return a `task_id`.
- `skipcap_get_result`: Wait for the answer of a task that returned `processing` with a `task_id`, without creating a new task.
- `skipcap_report`: Report `good` or `bad` for a completed task within five minutes after solving.
- `skipcap_balance`: Show the account balance and session spending counters, or a link to the dashboard if the balance cannot be read. Works without `SKIPCAP_API_KEY` for session counters only.
- `skipcap_list_types`: List available CAPTCHA types, required fields, and page marks without requiring `SKIPCAP_API_KEY` (docs resources starting at `skipcap://docs/llms.txt` also work keyless).

## Example prompts

Describe the page or file in plain words and let the agent choose the matching tool:

- `Solve the Turnstile on https://example.com/login`
- `The CAPTCHA image is in ./captcha.png`
- `Log in to https://example.com and solve the reCAPTCHA`

## Environment variables

Optional variables you can add next to `SKIPCAP_API_KEY` in the client configuration:

- `SKIPCAP_MAX_TASKS`: Maximum number of tasks the server may start in one session (default `100`, `0` for no limit).
- `SKIPCAP_WAIT_SECONDS`: Seconds a single `skipcap_solve` or `skipcap_get_result` call waits before returning `processing` (`10` to `280`, default `45`, fitting clients with a 60 s timeout).
- `SKIPCAP_BASE_URL`: Override the SkipCap API base URL (default `https://api.skipcap.io`; HTTPS is required except for localhost).

## If it does not work

- `missing_api_key`: add `SKIPCAP_API_KEY` to your client configuration and restart the client.
- The agent does not see SkipCap tools: restart the client and verify that the server starts from your terminal:

```sh
npx -y skipcap-mcp --version
```

For API error codes and task failures, see [Troubleshooting](https://skipcap.io/docs/troubleshooting.md).

## Pricing and spending

Every completed solve is charged from your SkipCap balance. Check current rates on the [Pricing](https://skipcap.io/en/pricing) page and track spending or top up in the [dashboard](https://skipcap.io/en/dashboard).

## Next steps

- Read [Getting started](https://skipcap.io/docs/getting-started.md) if you also want to call the HTTP API directly.
- See [Playwright](https://skipcap.io/docs/captcha-playwright.md) for inserting tokens in an automated browser.
- Browse all public error codes in [Troubleshooting](https://skipcap.io/docs/troubleshooting.md).

Before you build, check the [Supported CAPTCHA types](https://skipcap.io/en/capabilities) page: an endpoint being documented does not mean the feature is available.
