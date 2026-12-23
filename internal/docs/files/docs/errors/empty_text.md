# empty_text

The question or the grid task is empty

## What it means

A `text` task came without `text`, or a `grid` task came without `options.instructions`. The task is not created.

## What to do

Add the question in `text`, or the grid task (which tiles to select) in `options.instructions`.

## Can I retry?

No. The same request gets the same error: make the changes above first.

## Where it comes from

- Operations: [`POST /api/solve`](https://skipcap.io/en/docs/api-reference/solve), [`POST /api/submit`](https://skipcap.io/en/docs/api-reference/submit)
- HTTP status: 422

## Save the request ID

Note the X-Request-ID response header and the time of the request. Both are safe to share with support.

Never share your API token, cookies, proxy credentials or session data.

[Troubleshooting](https://skipcap.io/docs/troubleshooting.md)
