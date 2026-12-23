# ERROR_NO_SLOT_AVAILABLE

The task was not completed this time

## What it means

The service could not complete the task at this moment. Rarely an accepted task ends with this code.

The JSON API can also return this code in `error.message` of a [task that ended with an error](https://skipcap.io/docs/troubleshooting.md).

## What to do

Wait a few seconds and send the task again, with a longer pause after each attempt. If it keeps happening, write to support with the request ID.

## Can I retry?

Yes, after a pause. Make the pause longer after each failed attempt.

## Where it comes from

- Operations: [`POST /api/solve`](https://skipcap.io/en/docs/api-reference/solve), [`GET /api/result`](https://skipcap.io/en/docs/api-reference/getResult)
- HTTP status: 200

## Save the request ID

Note the X-Request-ID response header and the time of the request. Both are safe to share with support.

Never share your API token, cookies, proxy credentials or session data.

[Troubleshooting](https://skipcap.io/docs/troubleshooting.md)
