# CAPTCHA solver API quick start

Sign in with Google, create an API token, send a task and read the result. What is available now is on the [Supported CAPTCHA types](https://skipcap.io/en/capabilities) page.

## 1. Sign in with Google

No separate password: your Google account is enough.

- [Sign in](https://skipcap.io/en/sign-in)

## 2. Create an API token

After you sign in, create an API token in the dashboard. The token is shown only once, so copy and save it right away. Never send your token to support.

- [Open the dashboard](https://skipcap.io/en/dashboard)

## 3. Send a task and get the answer

Send the task to `POST /api/solve`: the server holds the request until the task is finished and returns the answer in the same response, the fastest way to get it. Put your API token from the dashboard in place of `YOUR_API_TOKEN`. If the task is solved, the response has the status `completed` and the answer in `answer`; if not, the status `failed` and a code in `error`. The `billing` field of a finished task shows whether it was charged to your balance: `charged: true` if it was, `false` if not.

```sh
curl https://api.skipcap.io/api/solve \
  -H "Authorization: Bearer YOUR_API_TOKEN" \
  -H "Content-Type: application/json" \
  -d '{
    "type": "text",
    "text": "What is 5 + 3?"
  }'
```

Response:

```json
{
  "task_id": "20261020153045.123456789",
  "status": "completed",
  "answer": "8",
  "billing": {
    "charged": true
  }
}
```

## 4. Long tasks: wait for the same task

If the server stops waiting before the task is finished, `POST /api/solve` returns HTTP 504 with `solve_timeout` and the `task_id`. Request `GET /api/result` with that `task_id` and `wait=60` right away: the server answers as soon as `status` is `completed` or `failed`, or after 60 seconds with the status `processing`; then send the same request again at once. An `image`, `text` or `grid` task is closed as `failed` with `solve_timeout` at that point, and `GET /api/result` returns that. If you need the `task_id` before the answer, send the task to `POST /api/submit`: it returns the `task_id` with the status `processing` at once, and the result comes the same way, with `wait=60`. Without `wait`, `GET /api/result` returns the current state at once. To send `POST /api/submit` or `POST /api/solve` again after a lost connection without a second task, repeat it with the same `Idempotency-Key` header, such as a UUID. The finished response is the same as in step 3; error codes are explained in [Troubleshooting](https://skipcap.io/docs/troubleshooting.md).

### Wait for the result by task_id

```sh
curl "https://api.skipcap.io/api/result?task_id=20261020153045.123456789&wait=60" \
  -H "Authorization: Bearer YOUR_API_TOKEN"
```

### Task ID first: send the task

```sh
curl https://api.skipcap.io/api/submit \
  -H "Authorization: Bearer YOUR_API_TOKEN" \
  -H "Content-Type: application/json" \
  -d '{
    "type": "image",
    "image": "iVBORw0KGgoAAAANSUhEUgAAAMgAAABGCAIAAAA..."
  }'
```

### Response: task accepted

```json
{
  "task_id": "20261020153045.123456789",
  "status": "processing"
}
```

## 5. Tell us whether the answer worked

Once you have used the answer on your site, send `POST /api/report` with the `task_id` and `result`: `bad` if the site rejected the answer, `good` if it accepted it, for example `{"task_id": "...", "result": "bad"}`. Reports are accepted within 5 minutes after the task is solved. They show us answers that sites reject.

## Official SDKs

Use an official client instead of writing the waiting and retry loop yourself. Every SDK covers image, text, grid, reCAPTCHA v2/v3 (including Enterprise), Cloudflare Turnstile (widget and challenge page), AWS WAF tokens, hCaptcha, and Akamai Web, returns typed results and errors, and reads `SKIPCAP_API_KEY` from the environment.

### Python (Python 3.11+)

[GitHub](https://github.com/skipcap-api/skipcap-python) · [PyPI](https://pypi.org/project/skipcap/)

```sh
pip install skipcap
```

### TypeScript / Node.js (Node.js 22.12+ (ESM))

[GitHub](https://github.com/skipcap-api/skipcap-typescript) · [npm](https://www.npmjs.com/package/skipcap)

```sh
npm install skipcap
```

### Go (Go 1.26+)

[GitHub](https://github.com/skipcap-api/skipcap-go) · [pkg.go.dev](https://pkg.go.dev/github.com/skipcap-api/skipcap-go)

```sh
go get github.com/skipcap-api/skipcap-go
```

### PHP (PHP 8.3+ (PSR-18))

[GitHub](https://github.com/skipcap-api/skipcap-php) · [Packagist](https://packagist.org/packages/skipcap/skipcap)

```sh
composer require skipcap/skipcap
```

### Rust (Rust 1.85+ (tokio + reqwest))

[GitHub](https://github.com/skipcap-api/skipcap-rust)

```toml
skipcap = { git = "https://github.com/skipcap-api/skipcap-rust", tag = "v0.4.0" }
```

PHP uses any PSR-18 HTTP client (for example `guzzlehttp/guzzle`): set a 5 s connect timeout, a 65–75 s total timeout, and turn redirects off.

Add the Rust line under `[dependencies]` in `Cargo.toml` to install the `v0.4.0` tag directly from Git.

## Guides

- [reCAPTCHA in Python](https://skipcap.io/docs/recaptcha-python.md): get a v2 or v3 token with the `skipcap` SDK and send it with the form.
- [Turnstile in Python](https://skipcap.io/docs/turnstile-python.md): get a Cloudflare Turnstile token with the `skipcap` SDK and use it on the page.
- [reCAPTCHA v3](https://skipcap.io/docs/recaptcha-v3.md): the site key, the action and the score.
- [CAPTCHA in Node.js](https://skipcap.io/docs/captcha-nodejs.md): one program with the `skipcap` SDK for reCAPTCHA and Turnstile.
- [CAPTCHA in Selenium](https://skipcap.io/docs/captcha-selenium.md) and [CAPTCHA in Playwright](https://skipcap.io/docs/captcha-playwright.md): the token in a page open in your browser.
- [Cloudflare challenge page](https://skipcap.io/docs/cloudflare-challenge.md): the “Just a moment…” page and its `page_data`.
- [AWS WAF guide](https://skipcap.io/docs/aws-waf.md): obtain an `aws-waf-token` cookie with your proxy and matching `User-Agent`.
- [hCaptcha guide](https://skipcap.io/docs/hcaptcha.md): solve checkbox, invisible, and Enterprise hCaptcha with optional proxy and `rqdata`.
- [Akamai guide](https://skipcap.io/docs/akamai.md): solve Akamai Web `sensor_v3`, `sbsd`, `xhr_overrides`, and `sec_cpt` checks in your HTTP session.

Before you build, check the [Supported CAPTCHA types](https://skipcap.io/en/capabilities) page: an endpoint being documented does not mean the feature is available.

[Every field and response of POST /api/solve is in the API reference](https://skipcap.io/en/docs/api-reference/solve)
