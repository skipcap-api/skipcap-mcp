# recaptcha_not_configured

reCAPTCHA solving is not available now

## What it means

Solving of reCAPTCHA tasks is not enabled now.

## What to do

Check the [Supported CAPTCHA types](https://skipcap.io/en/capabilities) page. If reCAPTCHA is listed as available there, write to support with the request ID.

## Can I retry?

Not until this type is available: until then the same request gets the same error.

## Where it comes from

- Operations: [`POST /api/solve`](https://skipcap.io/en/docs/api-reference/solve), [`POST /api/submit`](https://skipcap.io/en/docs/api-reference/submit)
- HTTP status: 503

## Save the request ID

Note the X-Request-ID response header and the time of the request. Both are safe to share with support.

Never share your API token, cookies, proxy credentials or session data.

[Troubleshooting](https://skipcap.io/docs/troubleshooting.md)
