# invalid_report_result

Unknown report result

## What it means

In `POST /api/report`, `result` is neither `bad` nor `good`.

## What to do

Send `bad` if the site rejected the answer, or `good` if it accepted it.

## Can I retry?

No. The same request gets the same error: make the changes above first.

## Where it comes from

- Operations: [`POST /api/report`](https://skipcap.io/en/docs/api-reference/report)
- HTTP status: 400

## Save the request ID

Note the X-Request-ID response header and the time of the request. Both are safe to share with support.

Never share your API token, cookies, proxy credentials or session data.

[Troubleshooting](https://skipcap.io/docs/troubleshooting.md)
