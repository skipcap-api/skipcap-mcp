# solve_timeout

The answer was not ready in time

## What it means

`POST /api/solve` stopped waiting and returned HTTP 504 with the `task_id`. An `image`, `text` or `grid` task is then closed as `failed` with `solve_timeout` in `error.message`; a `recaptcha_v2`, `recaptcha_v3`, `turnstile`, `aws_waf` or `hcaptcha` task may still finish.

The JSON API can also return this code in `error.message` of a [task that ended with an error](https://skipcap.io/docs/troubleshooting.md).

## What to do

Request `GET /api/result?task_id=...&wait=60` right away, and again at once while `status` is `processing`. If the task is `failed` with `solve_timeout`, send it again as a new task.

## Can I retry?

Check the result by `task_id` first; send a new task only if it ended with `solve_timeout`.

## Where it comes from

- Operations: [`POST /api/solve`](https://skipcap.io/en/docs/api-reference/solve)
- HTTP status: 504

## Save the request ID

Note the X-Request-ID response header and the time of the request. Both are safe to share with support.

Never share your API token, cookies, proxy credentials or session data.

[Troubleshooting](https://skipcap.io/docs/troubleshooting.md)
