# missing_akamai_params

Akamai task fields are missing

## What it means

An `akamai_web` task came without `material` (`family` and its matching inputs), or without `page_url` or `material.script_url` for a script flow (`page_url` and `script_url` are optional for `sec_cpt`).

## What to do

Pass `material` with a supported `family` and its required inputs for the step you are solving, plus `page_url` and `material.script_url` for script flows.

## Can I retry?

No. The same request gets the same error: make the changes above first.

## Where it comes from

- Operations: [`POST /api/solve`](https://skipcap.io/en/docs/api-reference/solve), [`POST /api/submit`](https://skipcap.io/en/docs/api-reference/submit)
- HTTP status: 422

## Save the request ID

Note the X-Request-ID response header and the time of the request. Both are safe to share with support.

Never share your API token, cookies, proxy credentials or session data.

[Troubleshooting](https://skipcap.io/docs/troubleshooting.md)
