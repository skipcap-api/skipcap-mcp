# unknown_status

The task state is unknown

## What it means

Rare: the server could not determine the state of the task.

## What to do

Request the result again after a pause. If the error repeats, write to support with the request ID.

## Can I retry?

Yes, after a pause. Make the pause longer after each failed attempt.

## Where it comes from

- Operations: [`POST /api/solve`](https://skipcap.io/en/docs/api-reference/solve), [`GET /api/result`](https://skipcap.io/en/docs/api-reference/getResult)
- HTTP status: 500

## Save the request ID

Note the X-Request-ID response header and the time of the request. Both are safe to share with support.

Never share your API token, cookies, proxy credentials or session data.

[Troubleshooting](https://skipcap.io/docs/troubleshooting.md)
