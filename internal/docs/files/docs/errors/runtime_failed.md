# runtime_failed

Akamai task failed

## What it means

The Akamai task did not produce an answer for this attempt. Inspect `error.akamai_failure` if present; unsolved tasks are not charged.

When a task ends with an error (HTTP 200, `status: failed`), the JSON API returns this code directly in `error.code` (and `error.akamai_failure.code` for `akamai_web` tasks), with prose in `error.message` ([details](https://skipcap.io/docs/troubleshooting.md)).

## What to do

Check that `material.script_units`, any `material.xhr_overrides`, and request header profile fields (`material.profile`, `user_agent`, `accept_language`) match what the page sent, then send a new task.

## Can I retry?

Yes. Send the task again as a new task.

## Where it comes from

- Operations: [`POST /api/solve`](https://skipcap.io/en/docs/api-reference/solve), [`GET /api/result`](https://skipcap.io/en/docs/api-reference/getResult)
- HTTP status: 200

## Save the request ID

Note the X-Request-ID response header and the time of the request. Both are safe to share with support.

Never share your API token, cookies, proxy credentials or session data.

[Troubleshooting](https://skipcap.io/docs/troubleshooting.md)
