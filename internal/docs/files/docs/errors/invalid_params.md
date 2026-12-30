# invalid_params

Required fields are missing or invalid

## What it means

A required field is missing, a field exceeds its allowed length or format, or paired fields such as `options.key`, `options.iv` and `options.context` were only partially provided.

## What to do

Check the API reference for the task type, send either all paired fields together or omit them all, and remove control characters or oversized values.

## Can I retry?

No. The same request gets the same error: make the changes above first.

## Where it comes from

- Operations: [`POST /api/solve`](https://skipcap.io/en/docs/api-reference/solve), [`POST /api/submit`](https://skipcap.io/en/docs/api-reference/submit)
- HTTP status: 422

## Save the request ID

Note the X-Request-ID response header and the time of the request. Both are safe to share with support.

Never share your API token, cookies, proxy credentials or session data.

[Troubleshooting](https://skipcap.io/docs/troubleshooting.md)
