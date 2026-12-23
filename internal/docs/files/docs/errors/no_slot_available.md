# no_slot_available

The task could not be accepted right now

## What it means

The service could not take the task at this moment. Your account and token do not affect this.

## What to do

Wait a few seconds and send the task again, with a longer pause after each attempt. If it keeps happening, write to support with the request ID.

## Can I retry?

Yes, after a pause. Make the pause longer after each failed attempt.

## Where it comes from

- Operations: [`POST /api/solve`](https://skipcap.io/en/docs/api-reference/solve), [`POST /api/submit`](https://skipcap.io/en/docs/api-reference/submit)
- HTTP status: 503

## Save the request ID

Note the X-Request-ID response header and the time of the request. Both are safe to share with support.

Never share your API token, cookies, proxy credentials or session data.

[Troubleshooting](https://skipcap.io/docs/troubleshooting.md)
