# ERROR_INTERNAL_ERROR

Server error

## What it means

The task failed for a reason that has no separate code: a server error or an unexpected problem while solving.

The JSON API can also return this code in `error.message` of a [task that ended with an error](https://skipcap.io/docs/troubleshooting.md).

## What to do

Send the task again after a pause. If it fails again for the same page, check the `data-sitekey` value you pass and the page address, then write to support with the request ID.

## Can I retry?

Yes. Send the task again as a new task.

## Where it comes from

- Operations: [`POST /api/solve`](https://skipcap.io/en/docs/api-reference/solve), [`GET /api/result`](https://skipcap.io/en/docs/api-reference/getResult)
- HTTP status: 200

## Save the request ID

Note the X-Request-ID response header and the time of the request. Both are safe to share with support.

Never share your API token, cookies, proxy credentials or session data.

[Troubleshooting](https://skipcap.io/docs/troubleshooting.md)
