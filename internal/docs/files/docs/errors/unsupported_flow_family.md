# unsupported_flow_family

Unknown Akamai flow family

## What it means

`material.family` on an `akamai_web` task is not one of the supported web flow families.

When a task ends with an error (HTTP 200, `status: failed`), the JSON API returns this code directly in `error.code` (and `error.akamai_failure.code` for `akamai_web` tasks), with prose in `error.message` ([details](https://skipcap.io/docs/troubleshooting.md)).

## What to do

Set `material.family` to `sensor_v3`, `sensor_v2`, `sbsd`, `interstitial` or `sec_cpt` and pass the inputs that family requires.

## Can I retry?

No. The same request gets the same error: make the changes above first.

## Where it comes from

- Operations: [`POST /api/solve`](https://skipcap.io/en/docs/api-reference/solve), [`POST /api/submit`](https://skipcap.io/en/docs/api-reference/submit), [`GET /api/result`](https://skipcap.io/en/docs/api-reference/getResult)
- HTTP status: 200, 422

## Save the request ID

Note the X-Request-ID response header and the time of the request. Both are safe to share with support.

Never share your API token, cookies, proxy credentials or session data.

[Troubleshooting](https://skipcap.io/docs/troubleshooting.md)
