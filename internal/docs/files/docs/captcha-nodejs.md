# Solve CAPTCHA in Node.js

One Node.js program for reCAPTCHA v2, reCAPTCHA v3 and Cloudflare Turnstile, with the built-in `fetch` and no packages. It gets a token from the API and sends it with the form.

## What you need

- An API token. [Sign in](https://skipcap.io/en/sign-in) with Google and create a token in the [dashboard](https://skipcap.io/en/dashboard); the code below has `YOUR_API_TOKEN` in its place.
- Node.js 18 or newer: `fetch` is built in, so nothing needs to be installed.
- The site key and the address of the page: where to find them is on the [reCAPTCHA](https://skipcap.io/en/captcha-solver-api/recaptcha) and [Cloudflare Turnstile](https://skipcap.io/en/captcha-solver-api/turnstile) pages.

## The complete program

Save the code as `solve.mjs`, put your API token in place of `YOUR_API_TOKEN` and replace the site key and the page address with your own. Run it with `node solve.mjs`.

`solveOnce()` sends the task to `POST /api/solve`, which returns the token in the same response. After HTTP 504 with `solve_timeout`, `waitForResult()` requests `GET /api/result` with `wait=60` for the same task, without a pause, and after `ERROR_RATE_LIMIT`, a server error or a lost connection asks again after a short pause. `solve()` sends a new task only after a failed task or a rejected `POST /api/solve`, two attempts in all. To get the `task_id` first, use `waitForResult(await submit(task))`.

The program does not call `report()` itself: if the site rejected the token, call it where the comment shows, within 5 minutes after the task is solved.

```js
// Get a reCAPTCHA or Turnstile token from the SkipCap API and send it with a
// form. Node.js 18 or newer: fetch is built in, no packages are needed.

const API = "https://api.skipcap.io";
const API_TOKEN = "YOUR_API_TOKEN"; // the API token of your dashboard
const HEADERS = {
  Authorization: `Bearer ${API_TOKEN}`,
  "Content-Type": "application/json",
};

// Codes after which GET /api/result is asked again for the same task.
const POLL_AGAIN_CODES = new Set([
  "ERROR_RATE_LIMIT",
  "internal_error",
  "unknown_status",
]);

// Codes after which a new task is sent after a pause.
const RETRY_CODES = new Set([
  "ERROR_CAPTCHA_UNSOLVABLE",
  "ERROR_TURNSTILE_TIMEOUT",
  "ERROR_RATE_LIMIT",
  "quota_unavailable",
  "balance_unavailable",
  "no_slot_available",
  "idempotency_unavailable",
  "internal_error",
  "unknown_status",
  "ERROR_NO_SLOT_AVAILABLE",
  "ERROR_INTERNAL_ERROR",
]);

const sleep = (ms) => new Promise((resolve) => setTimeout(resolve, ms));

class SkipCapError extends Error {
  constructor(code, message = "", taskId) {
    super(message ? `${code}: ${message}` : code);
    this.code = code;
    this.taskId = taskId;
  }
}

// Return the JSON body, or throw SkipCapError with the error code.
async function check(response) {
  const text = await response.text();
  let body;
  try {
    body = JSON.parse(text);
  } catch {
    // Too many requests may come as plain text: ERROR_RATE_LIMIT.
    if (text.trim() === "ERROR_RATE_LIMIT") {
      throw new SkipCapError("ERROR_RATE_LIMIT");
    }
    throw new SkipCapError(String(response.status), "not JSON");
  }
  if (response.ok) {
    return body;
  }
  // {"status": 0, "request": "ERROR_RATE_LIMIT"} is the JSON form of it.
  const code = body?.error?.code ?? body?.request;
  throw new SkipCapError(
    code ?? String(response.status),
    body?.error?.message,
    body?.task_id,
  );
}

// Return a completed task; throw SkipCapError for a failed one.
function finished(result) {
  if (result.status === "failed") {
    // error.code is solver_error; error.message names the reason.
    throw new SkipCapError(result.error.message);
  }
  return result;
}

// GET /api/result with wait: the server answers as soon as the task is
// finished, or after up to 60 seconds with the status processing.
async function waitForResult(taskId, deadline = 180_000) {
  const giveUp = Date.now() + deadline;
  for (;;) {
    const left = Math.floor((giveUp - Date.now()) / 1000);
    if (left < 1) {
      throw new Error(`task ${taskId} is still processing`);
    }
    const url = new URL("/api/result", API);
    url.searchParams.set("task_id", taskId);
    url.searchParams.set("wait", String(Math.min(60, left)));
    let response;
    let result;
    try {
      response = await fetch(url, {
        headers: HEADERS,
        signal: AbortSignal.timeout(75_000),
      });
      result = await check(response);
    } catch (error) {
      // HTTP 5xx with an answer that is not JSON is temporary too; so are a
      // lost connection and a timeout: the task goes on, wait again.
      const final =
        error instanceof SkipCapError &&
        !POLL_AGAIN_CODES.has(error.code) &&
        !error.code.startsWith("5");
      if (final) {
        throw error;
      }
      await sleep(Number(response?.headers.get("Retry-After") ?? 2) * 1000);
      continue;
    }
    if (result.status !== "processing") {
      return finished(result);
    }
  }
}

// POST /api/solve: the server holds the request until the answer is ready.
// If it stops waiting first, HTTP 504 solve_timeout brings the task_id: then
// wait for the same task, without a pause.
async function solveOnce(task) {
  const response = await fetch(`${API}/api/solve`, {
    method: "POST",
    headers: HEADERS,
    body: JSON.stringify(task),
    signal: AbortSignal.timeout(75_000),
  });
  let result;
  try {
    result = await check(response);
  } catch (error) {
    if (response.status !== 504 || error.code !== "solve_timeout") {
      throw error;
    }
    return waitForResult(error.taskId);
  }
  return finished(result);
}

// POST /api/submit: only the task_id, at once. When you need it before the
// answer, use waitForResult(await submit(task)) instead of solveOnce().
async function submit(task) {
  const response = await fetch(`${API}/api/submit`, {
    method: "POST",
    headers: HEADERS,
    body: JSON.stringify(task),
    signal: AbortSignal.timeout(30_000),
  });
  return (await check(response)).task_id;
}

// Get the answer; send the task again where it helps.
async function solve(task, attempts = 2) {
  for (let attempt = 1; ; attempt += 1) {
    try {
      return await solveOnce(task);
    } catch (error) {
      const retry = error instanceof SkipCapError && RETRY_CODES.has(error.code);
      if (!retry || attempt === attempts) {
        throw error;
      }
      await sleep(10_000);
    }
  }
}

// POST /api/report within 5 minutes: did the site accept the answer?
async function report(taskId, worked) {
  const response = await fetch(`${API}/api/report`, {
    method: "POST",
    headers: HEADERS,
    body: JSON.stringify({ task_id: taskId, result: worked ? "good" : "bad" }),
    signal: AbortSignal.timeout(30_000),
  });
  await check(response);
}

const task = {
  type: "recaptcha_v2",
  site_key: "6LeIxAcTAAAAAJcZVRqyHh71UMIEGNQ_MXjiZKhI",
  page_url: "https://example.com/login"
};
const result = await solve(task);
const token = result.answer;

// Send the token the way the page does: here, in the g-recaptcha-response
// field of the form, next to the other fields of that form.
const page = await fetch("https://example.com/login", {
  method: "POST",
  body: new URLSearchParams({ username: "demo", "g-recaptcha-response": token }),
  signal: AbortSignal.timeout(30_000),
});
// If the site rejected the token:
// await report(result.task_id, false);
console.log(page.status);
```

## reCAPTCHA v3

For reCAPTCHA v3, replace the task with this one: `type: recaptcha_v3` and, in `options.action`, the action the page passes to `grecaptcha.execute`, exactly as written. The rest stays the same. More about the action: [reCAPTCHA v3](https://skipcap.io/docs/recaptcha-v3.md).

```js
const task = {
  type: "recaptcha_v3",
  site_key: "YOUR_V3_SITE_KEY",
  page_url: "https://example.com/login",
  options: {
    action: "login"
  }
};
```

## Cloudflare Turnstile

For Turnstile, replace the end of the program, from `const task`, with this code. The token goes into the `cf-turnstile-response` field, with the User-Agent from `metadata.user_agent` of the answer.

On the “Just a moment…” page the token goes back into the browser instead: see [the Cloudflare challenge page](https://skipcap.io/docs/cloudflare-challenge.md).

```js
const task = {
  type: "turnstile",
  site_key: "1x00000000000000000000AA",
  page_url: "https://example.com/login"
};
const result = await solve(task);
const token = result.answer;
// The User-Agent to use when applying the token, when the answer has one.
const userAgent = result.metadata?.user_agent;

const page = await fetch("https://example.com/login", {
  method: "POST",
  headers: userAgent ? { "User-Agent": userAgent } : {},
  body: new URLSearchParams({ username: "demo", "cf-turnstile-response": token }),
  signal: AbortSignal.timeout(30_000),
});
// If the site rejected the token:
// await report(result.task_id, false);
console.log(page.status);
```

## Errors and what to do

A rejected request comes with an HTTP status of 400 or higher and a code in `error.code`; `check()` throws `SkipCapError` with that code. Compare the code, not `message`: the message is for people and may change. Too many requests may be answered with `ERROR_RATE_LIMIT` as plain text.

A task that ended without a token comes back with HTTP 200 and `status: failed`, from `POST /api/solve` or `GET /api/result`, and the reason is in `error.message`. Every code has a page with what to do: [Troubleshooting](https://skipcap.io/docs/troubleshooting.md).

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

- [reCAPTCHA in Python](https://skipcap.io/docs/recaptcha-python.md) and [Turnstile in Python](https://skipcap.io/docs/turnstile-python.md): the same steps in Python, with the field tables.
- [CAPTCHA in Playwright](https://skipcap.io/docs/captcha-playwright.md): the token in a page open in the browser.
- [POST /api/solve](https://skipcap.io/en/docs/api-reference/solve) and [GET /api/result](https://skipcap.io/en/docs/api-reference/getResult) in the API reference: every field and response.

Before you build, check the [Supported CAPTCHA types](https://skipcap.io/en/capabilities) page: an endpoint being documented does not mean the feature is available.
