# quota_unavailable

The account request limit cannot be checked

## What it means

The server could not check the request limit of your account, so the task was not created.

## What to do

Retry after a pause. If the error repeats, write to support at support@skipcap.io with the request ID.

## Can I retry?

Yes, after a pause. Make the pause longer after each failed attempt.

## Where it comes from

- Operations: [`POST /api/solve`](https://skipcap.io/en/docs/api-reference/solve), [`POST /api/submit`](https://skipcap.io/en/docs/api-reference/submit)
- HTTP status: 503

## Save the request ID

Note the X-Request-ID response header and the time of the request. Both are safe to share with support.

Never share your API token, cookies, proxy credentials or session data.

[Troubleshooting](https://skipcap.io/docs/troubleshooting.md)
