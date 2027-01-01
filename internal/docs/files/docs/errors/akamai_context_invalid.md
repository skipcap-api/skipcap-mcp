# akamai_context_invalid

Continuation context rejected

## What it means

The `material.context` token was invalid, reached the 8-step chain limit, or its session fields (`page_url`, `material.script_url`, `material.profile`, `user_agent`, `accept_language`, `material.client_ip`) differed from step 1. Unsolved tasks are not charged.

When a task ends with an error (HTTP 200, `status: failed`), the JSON API returns this code directly in `error.code` (and `error.akamai_failure.code` for `akamai_web` tasks), with prose in `error.message` ([details](https://skipcap.io/docs/troubleshooting.md)).

## What to do

Keep those session fields identical across steps (do not omit or switch `material.client_ip`), or start a fresh chain from step 1.

## Can I retry?

No. The same request gets the same error: make the changes above first.

## Where it comes from

- Operations: [`POST /api/solve`](https://skipcap.io/en/docs/api-reference/solve), [`GET /api/result`](https://skipcap.io/en/docs/api-reference/getResult)
- HTTP status: 200

## Save the request ID

Note the X-Request-ID response header and the time of the request. Both are safe to share with support.

Never share your API token, cookies, proxy credentials or session data.

[Troubleshooting](https://skipcap.io/docs/troubleshooting.md)
