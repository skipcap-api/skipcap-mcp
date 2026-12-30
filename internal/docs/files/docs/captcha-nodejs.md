# Solve CAPTCHA in Node.js

One Node.js program using the official `skipcap` SDK for reCAPTCHA v2, reCAPTCHA v3, and Cloudflare Turnstile. It gets a token through the SDK and submits your form with built-in `fetch`.

## What you need

- An API token. [Sign in](https://skipcap.io/en/sign-in) with Google and create a token in the [dashboard](https://skipcap.io/en/dashboard), then set `SKIPCAP_API_KEY` in your environment (or pass `new SkipCap({ apiKey: "YOUR_API_TOKEN" })`).
- Node.js 22.12+ (ESM) and the `skipcap` package (`fetch` is built in for submitting your target form).
- The site key and the address of the page: where to find them is on the [reCAPTCHA](https://skipcap.io/en/captcha-solver-api/recaptcha) and [Cloudflare Turnstile](https://skipcap.io/en/captcha-solver-api/turnstile) pages.

```sh
npm install skipcap
```

## The complete program

Save the code as `solve.mjs`, export `SKIPCAP_API_KEY` (or pass `apiKey` to `new SkipCap(...)`), replace the site key and page address with your own, and run `node solve.mjs`.

`client.recaptchaV2(...)` sends `POST /api/solve`, automatically continues with `GET /api/result` (`wait=60`) after HTTP 504 `solve_timeout`, and retries transient errors with `Idempotency-Key` protection. If you need `taskId` before the token is ready, call `const taskId = await client.submit(task)` followed by `await client.wait(taskId)`.

The SDK never calls `client.report()` automatically: after verifying the real site response, report `"good"` or `"bad"` where the comment shows, within 5 minutes of completion.

```js
// Get a reCAPTCHA token with the SkipCap SDK and send it with a form.
// Node.js 22.12+ (ESM). Reads SKIPCAP_API_KEY from the environment,
// or pass new SkipCap({ apiKey: "YOUR_API_TOKEN" }).
import {
  InsufficientBalanceError,
  SkipCap,
  SkipCapError,
  TaskFailedError,
} from "skipcap";

const client = new SkipCap();

let solution;
try {
  solution = await client.recaptchaV2({
    siteKey: "6LeIxAcTAAAAAJcZVRqyHh71UMIEGNQ_MXjiZKhI",
    pageUrl: "https://example.com/login",
  });
} catch (error) {
  if (error instanceof InsufficientBalanceError) {
    console.error("Top up your balance in the SkipCap dashboard.");
    process.exit(1);
  }
  if (error instanceof TaskFailedError) {
    console.error(`Task ${error.taskId} failed: ${error.code}`);
    process.exit(1);
  }
  if (error instanceof SkipCapError) {
    console.error(`SkipCap error: ${error.message}`);
    process.exit(1);
  }
  throw error;
}

// Send the token the way the page does: here, in the g-recaptcha-response
// field of the form, next to the other fields of that form.
const page = await fetch("https://example.com/login", {
  method: "POST",
  body: new URLSearchParams({
    username: "demo",
    "g-recaptcha-response": solution.answer,
  }),
  signal: AbortSignal.timeout(30_000),
});
// Report only after checking the real site response (within 5 minutes):
// await client.report(solution.taskId, accepted ? "good" : "bad");
console.log(page.status);
```

## reCAPTCHA v3

For reCAPTCHA v3, replace the `client.recaptchaV2(...)` call with `client.recaptchaV3(...)` and pass the action the page gives to `grecaptcha.execute` in `action`, exactly as written. The rest stays the same. More about the action: [reCAPTCHA v3](https://skipcap.io/docs/recaptcha-v3.md).

```js
const solution = await client.recaptchaV3({
  siteKey: "YOUR_V3_SITE_KEY",
  pageUrl: "https://example.com/login",
  action: "login",
});
```

## Cloudflare Turnstile

For Turnstile, call `client.turnstile(...)` and submit `solution.answer` in `cf-turnstile-response`, forwarding `solution.userAgent` in the `User-Agent` header.

On the “Just a moment…” page the token goes back into the browser instead: see [the Cloudflare challenge page](https://skipcap.io/docs/cloudflare-challenge.md).

```js
const solution = await client.turnstile({
  siteKey: "1x00000000000000000000AA",
  pageUrl: "https://example.com/login",
});

const page = await fetch("https://example.com/login", {
  method: "POST",
  headers: solution.userAgent ? { "User-Agent": solution.userAgent } : {},
  body: new URLSearchParams({
    username: "demo",
    "cf-turnstile-response": solution.answer,
  }),
  signal: AbortSignal.timeout(30_000),
});
// Report only after checking the real site response (within 5 minutes):
// await client.report(solution.taskId, accepted ? "good" : "bad");
console.log(page.status);
```

## Errors and what to do

The SDK throws typed subclasses of `SkipCapError`, such as `InsufficientBalanceError`, `AuthenticationError`, `RateLimitError`, and `TaskFailedError`. Compare `error.code` against the documented error codes, not the human-readable message.

Every API and task error code has a page with what to do: [Troubleshooting](https://skipcap.io/docs/troubleshooting.md).

- [`missing_recaptcha_params`](https://skipcap.io/docs/errors/missing_recaptcha_params.md): `site_key` or `page_url` is empty.
- [`missing_turnstile_params`](https://skipcap.io/docs/errors/missing_turnstile_params.md): `site_key` or `page_url` is empty.
- [`invalid_recaptcha_action`](https://skipcap.io/docs/errors/invalid_recaptcha_action.md): `options.action` is missing or has characters other than letters, digits, underscores and slashes.
- [`ERROR_CAPTCHA_UNSOLVABLE`](https://skipcap.io/docs/errors/ERROR_CAPTCHA_UNSOLVABLE.md): The task was not solved. Check the site key and the page address, then send a new task.
- [`ERROR_TURNSTILE_TIMEOUT`](https://skipcap.io/docs/errors/ERROR_TURNSTILE_TIMEOUT.md): Turnstile was not solved in time. Send the task again as a new task.
- [`missing_auth`](https://skipcap.io/docs/errors/missing_auth.md): The request has no `Authorization` header. Send `Authorization: Bearer YOUR_API_TOKEN` with your token from the dashboard.
- [`invalid_api_key`](https://skipcap.io/docs/errors/invalid_api_key.md): The API token is not accepted. Copy it from the dashboard again or create a new one.
- [`ERROR_RATE_LIMIT`](https://skipcap.io/docs/errors/ERROR_RATE_LIMIT.md): Too many requests. Pause, then send the request again, and make the pause longer after each attempt.
- [`no_slot_available`](https://skipcap.io/docs/errors/no_slot_available.md): The task could not be accepted right now. Send it again after a pause.
- [`internal_error`](https://skipcap.io/docs/errors/internal_error.md): Server error. Send the request again after a pause; if it repeats, write to support with the `X-Request-ID` of the response.

## Next steps

- [reCAPTCHA in Python](https://skipcap.io/docs/recaptcha-python.md) and [Turnstile in Python](https://skipcap.io/docs/turnstile-python.md): the same SDK workflow in Python, with field tables.
- [CAPTCHA in Playwright](https://skipcap.io/docs/captcha-playwright.md): the token in a page open in the browser, plus Puppeteer, Patchright, and Nodriver.
- [POST /api/solve](https://skipcap.io/en/docs/api-reference/solve) and [GET /api/result](https://skipcap.io/en/docs/api-reference/getResult) in the API reference: every field and response.

Before you build, check the [Supported CAPTCHA types](https://skipcap.io/en/capabilities) page: an endpoint being documented does not mean the feature is available.
