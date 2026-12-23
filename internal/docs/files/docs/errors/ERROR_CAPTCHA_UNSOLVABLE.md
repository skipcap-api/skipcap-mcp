# ERROR_CAPTCHA_UNSOLVABLE

The task could not be solved

## What it means

The task was accepted, but no answer was found for it.

The JSON API can also return this code in `error.message` of a [task that ended with an error](https://skipcap.io/docs/troubleshooting.md).

## What to do

Send the task again. If the same CAPTCHA fails again, check that the image is sharp and complete, or that the page parameters are right.

## Can I retry?

Yes. Send the task again as a new task.

## Where it comes from

- Operations: [`POST /api/solve`](https://skipcap.io/en/docs/api-reference/solve), [`GET /api/result`](https://skipcap.io/en/docs/api-reference/getResult)
- HTTP status: 200

## Save the request ID

Note the X-Request-ID response header and the time of the request. Both are safe to share with support.

Never share your API token, cookies, proxy credentials or session data.

[Troubleshooting](https://skipcap.io/docs/troubleshooting.md)
