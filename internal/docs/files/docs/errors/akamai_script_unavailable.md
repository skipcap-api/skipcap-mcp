# akamai_script_unavailable

Challenge script unavailable

## What it means

The script referenced by `material.script_hash` or bare `material.context` is unavailable for lookup. Unsolved tasks are not charged.

When a task ends with an error (HTTP 200, `status: failed`), the JSON API returns this code directly in `error.code` (and `error.akamai_failure.code` for `akamai_web` tasks), with prose in `error.message` ([details](https://skipcap.io/docs/troubleshooting.md)).

## What to do

Send the full `material.script` or include `material.script_units` alongside `material.context` on follow-up steps.

## Can I retry?

No. The same request gets the same error: make the changes above first.

## Where it comes from

- Operations: [`POST /api/solve`](https://skipcap.io/en/docs/api-reference/solve), [`GET /api/result`](https://skipcap.io/en/docs/api-reference/getResult)
- HTTP status: 200

## Save the request ID

Note the X-Request-ID response header and the time of the request. Both are safe to share with support.

Never share your API token, cookies, proxy credentials or session data.

[Troubleshooting](https://skipcap.io/docs/troubleshooting.md)
