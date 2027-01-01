# akamai_not_configured

Akamai solving is not available now

## What it means

Solving of Akamai tasks is not enabled now.

When a task ends with an error (HTTP 200, `status: failed`), the JSON API returns this code directly in `error.code` (and `error.akamai_failure.code` for `akamai_web` tasks), with prose in `error.message` ([details](https://skipcap.io/docs/troubleshooting.md)).

## What to do

Check the [Supported CAPTCHA types](https://skipcap.io/en/capabilities) page. If Akamai Bot Manager is listed as available there, write to support with the request ID.

## Can I retry?

Not until this type is available: until then the same request gets the same error.

## Where it comes from

- Operations: [`POST /api/solve`](https://skipcap.io/en/docs/api-reference/solve), [`POST /api/submit`](https://skipcap.io/en/docs/api-reference/submit), [`GET /api/result`](https://skipcap.io/en/docs/api-reference/getResult)
- HTTP status: 200, 503

## Save the request ID

Note the X-Request-ID response header and the time of the request. Both are safe to share with support.

Never share your API token, cookies, proxy credentials or session data.

[Troubleshooting](https://skipcap.io/docs/troubleshooting.md)
