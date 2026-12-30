# Solve CAPTCHA in Playwright

A standalone Python program for a page open in Playwright using the official `skipcap` SDK: it reads the site key of reCAPTCHA v2 or Turnstile, gets a token, injects it into the widget's form, and submits cleanly.

## What you need

- An API token. [Sign in](https://skipcap.io/en/sign-in) with Google, create a token in the [dashboard](https://skipcap.io/en/dashboard), and set `SKIPCAP_API_KEY` (or pass `SkipCap("YOUR_API_TOKEN")`).
- Python 3.11+, the `skipcap` SDK, and Playwright for Python with its Chromium.
- The address of the page containing the widget — this script is self-contained and needs no extra helper files.

```sh
python3 -m pip install skipcap playwright
python3 -m playwright install chromium
```

## Find the widget and its site key

The program looks for the widget on the open page: `.g-recaptcha` for reCAPTCHA and `.cf-turnstile` for Turnstile, and reads its `data-sitekey`. `page_url` is the address of the open page.

If the site draws the widget from a script, take the key from the `grecaptcha.render` or `turnstile.render` call instead, and change the `[data-sitekey]` selector in `WIDGETS` to the element the widget is drawn in.

## The complete program

Save the code as `playwright_captcha.py`, export `SKIPCAP_API_KEY`, replace the sample address with your page, and run `python3 playwright_captcha.py`.

`solve_widget()` finds the widget, solves it through `SkipCap`, writes the token into the widget's enclosing `<form>`, and invokes `data-callback` if present. If the callback did not run, the script clicks the submit button, then waits with `page.wait_for_load_state("networkidle")` and prints the page address and title. The browser is closed even when something fails.

```python
"""Solve reCAPTCHA v2 or Turnstile on a page open in Playwright."""

from playwright.sync_api import sync_playwright
from skipcap import SkipCap

# Map each task type to its widget selector and hidden response field.
WIDGETS = {
    "recaptcha_v2": (".g-recaptcha[data-sitekey]", "g-recaptcha-response"),
    "turnstile": (".cf-turnstile[data-sitekey]", "cf-turnstile-response"),
}

PUT_TOKEN = """(widget, [name, token, callback]) => {
  const form = widget && typeof widget.closest === "function"
    ? widget.closest("form")
    : null;
  const allFields = Array.from(document.getElementsByName(name));
  const scoped = form ? allFields.filter((el) => form.contains(el)) : [];
  const fields = scoped.length ? scoped : allFields;
  for (const field of fields) field.value = token;
  let owner = window;
  let handler = window;
  for (const part of callback ? callback.split(".") : []) {
    owner = handler;
    handler = handler == null ? undefined : handler[part];
  }
  const called = Boolean(callback) && typeof handler === "function";
  if (called) handler.call(owner, token);
  return [fields.length, called];
}"""


def warn_user_agent(sent, solution):
    """Say so when the answer names a User-Agent other than the one sent."""
    if sent and solution.user_agent and solution.user_agent != sent:
        print(f"Warning: apply the token with the User-Agent {solution.user_agent}")


def solve_widget(client, page, kind):
    """Get a token for the widget of the page and give it to the page."""
    selector, field = WIDGETS[kind]
    widget = page.locator(selector).first
    site_key = widget.get_attribute("data-sitekey")
    if kind == "turnstile":
        user_agent = page.evaluate("navigator.userAgent")
        solution = client.turnstile(
            site_key=site_key,
            page_url=page.url,
            action=widget.get_attribute("data-action") or None,
            data=widget.get_attribute("data-cdata") or None,
            user_agent=user_agent,
        )
        warn_user_agent(user_agent, solution)
    else:
        solution = client.recaptcha_v2(
            site_key=site_key,
            page_url=page.url,
        )
    callback = widget.get_attribute("data-callback")
    filled, called = widget.evaluate(PUT_TOKEN, [field, solution.answer, callback])
    if not filled and not called:
        raise RuntimeError(f"the page has no {field} field and no callback")
    return solution, called


if __name__ == "__main__":
    # Reads SKIPCAP_API_KEY from the environment, or pass SkipCap("YOUR_API_TOKEN").
    with SkipCap() as client, sync_playwright() as playwright:
        browser = playwright.chromium.launch()
        try:
            page = browser.new_page()
            page.goto("https://example.com/login")
            solution, called = solve_widget(client, page, "recaptcha_v2")
            # Skip clicking if data-callback already submits the form.
            if not called:
                page.click("form [type=submit]")
            page.wait_for_load_state("networkidle")
            print(page.url, page.title())
        finally:
            browser.close()
```

## How the token gets onto the page

The widget keeps its token in a hidden field: `g-recaptcha-response` for reCAPTCHA, `cf-turnstile-response` for Turnstile. The script scopes injection to the widget's enclosing `<form>` (falling back to document-wide fields if the widget is outside a form).

If the widget has a `data-callback` attribute, the script calls that function with the token and skips the extra submit click when the callback already handles submission.

Use the token soon: it is valid for a short time and only once. How long, is on the [reCAPTCHA](https://skipcap.io/en/captcha-solver-api/recaptcha) and [Cloudflare Turnstile](https://skipcap.io/en/captcha-solver-api/turnstile) pages.

## Turnstile

For Turnstile, call `solve_widget(client, page, "turnstile")`. The script passes the browser's `navigator.userAgent` as `user_agent` and forwards `data-action` and `data-cdata` as `action` and `data`. If `solution.user_agent` differs from the browser User-Agent, it prints a warning.

## reCAPTCHA v3 and the challenge page

reCAPTCHA v3 has no widget on the page: take the key and the action from `grecaptcha.execute` and call `client.recaptcha_v3(...)`, as on [reCAPTCHA v3](https://skipcap.io/docs/recaptcha-v3.md).

On the Cloudflare “Just a moment…” page the token goes back through the callback of `turnstile.render`: see [the Cloudflare challenge page](https://skipcap.io/docs/cloudflare-challenge.md).

For AWS WAF HTTP 202 challenges or HTTP 405 CAPTCHAs, obtain `aws-waf-token` through the same proxy and add it to the browser context with `solution.user_agent`: see the [AWS WAF guide](https://skipcap.io/docs/aws-waf.md).

For hCaptcha checkbox, invisible, and Enterprise widgets, see the [hCaptcha guide](https://skipcap.io/docs/hcaptcha.md).

SDK errors inherit from `SkipCapError`; what each error code means is in [Troubleshooting](https://skipcap.io/docs/troubleshooting.md).

## Other browser tools: Puppeteer, Patchright, and Nodriver

The same SDK flow — read `data-sitekey` and `navigator.userAgent`, request a token from SkipCap, scope injection to the enclosing `<form>`, and avoid double submission — works across other browser libraries. Set `SKIPCAP_API_KEY` before running any snippet below.

### Puppeteer (Node.js)

Use the `skipcap` npm package with Puppeteer in Node.js 22.12+ (ESM). For reCAPTCHA v2, swap `client.turnstile(...)` for `client.recaptchaV2(...)` and inject into `g-recaptcha-response`.

```js
// npm install skipcap puppeteer
import puppeteer from "puppeteer";
import { SkipCap } from "skipcap";

const client = new SkipCap();
const browser = await puppeteer.launch();
try {
  const page = await browser.newPage();
  await page.goto("https://example.com/login", { waitUntil: "domcontentloaded" });
  const siteKey = await page.$eval(
    ".cf-turnstile[data-sitekey]",
    (el) => el.getAttribute("data-sitekey"),
  );
  const userAgent = await page.evaluate(() => navigator.userAgent);
  const solution = await client.turnstile({
    siteKey,
    pageUrl: page.url(),
    userAgent,
  });
  const called = await page.$eval(
    ".cf-turnstile[data-sitekey]",
    (el, token) => {
      const form = el.closest("form");
      const all = Array.from(document.getElementsByName("cf-turnstile-response"));
      const scoped = form ? all.filter((field) => form.contains(field)) : [];
      for (const field of scoped.length ? scoped : all) field.value = token;
      const cb = el.getAttribute("data-callback");
      if (cb && typeof window[cb] === "function") {
        window[cb](token);
        return true;
      }
      return false;
    },
    solution.answer,
  );
  if (!called) {
    await Promise.all([
      page.waitForNavigation({ waitUntil: "networkidle0" }),
      page.click("form [type=submit]"),
    ]);
  }
} finally {
  await browser.close();
}
```

### Patchright (Python)

Patchright keeps the Playwright sync API surface: switch the import to `patchright.sync_api` and use `SkipCap` directly.

```python
# python3 -m pip install skipcap patchright
from patchright.sync_api import sync_playwright
from skipcap import SkipCap

with SkipCap() as client, sync_playwright() as playwright:
    browser = playwright.chromium.launch(headless=False)
    try:
        page = browser.new_page()
        page.goto("https://example.com/login")
        widget = page.locator(".cf-turnstile[data-sitekey]").first
        user_agent = page.evaluate("navigator.userAgent")
        solution = client.turnstile(
            site_key=widget.get_attribute("data-sitekey"),
            page_url=page.url,
            user_agent=user_agent,
        )
        called = widget.evaluate(
            """(el, token) => {
              const form = el.closest("form");
              const all = Array.from(document.getElementsByName("cf-turnstile-response"));
              const scoped = form ? all.filter((field) => form.contains(field)) : [];
              for (const field of scoped.length ? scoped : all) field.value = token;
              const cb = el.getAttribute("data-callback");
              if (cb && typeof window[cb] === "function") { window[cb](token); return true; }
              return false;
            }""",
            solution.answer,
        )
        if not called:
            page.click("form [type=submit]")
        page.wait_for_load_state("networkidle")
    finally:
        browser.close()
```

### Nodriver (Python async)

Nodriver runs on `asyncio`, so pair it with `AsyncSkipCap` to keep the event loop non-blocking while waiting for the token.

```python
# python3 -m pip install skipcap nodriver
import asyncio
import json

import nodriver as uc
from skipcap import AsyncSkipCap


async def main():
    browser = await uc.start()
    try:
        tab = await browser.get("https://example.com/login")
        site_key = await tab.evaluate(
            'document.querySelector(".cf-turnstile[data-sitekey]")?.getAttribute("data-sitekey")'
        )
        user_agent = await tab.evaluate("navigator.userAgent")
        async with AsyncSkipCap() as client:
            solution = await client.turnstile(
                site_key=site_key,
                page_url=tab.url,
                user_agent=user_agent,
            )
        token_json = json.dumps(solution.answer)
        called = await tab.evaluate(
            f"""(() => {{
              const el = document.querySelector(".cf-turnstile[data-sitekey]");
              const form = el ? el.closest("form") : null;
              const all = Array.from(document.getElementsByName("cf-turnstile-response"));
              const scoped = form ? all.filter((field) => form.contains(field)) : [];
              for (const field of scoped.length ? scoped : all) field.value = {token_json};
              const cb = el ? el.getAttribute("data-callback") : null;
              if (cb && typeof window[cb] === "function") {{ window[cb]({token_json}); return true; }}
              return false;
            }})()"""
        )
        if not called:
            button = await tab.select("form [type=submit]")
            await button.click()
    finally:
        browser.stop()


if __name__ == "__main__":
    asyncio.run(main())
```

## Next steps

- [CAPTCHA in Selenium](https://skipcap.io/docs/captcha-selenium.md): the same standalone SDK program for Selenium.
- [reCAPTCHA in Python](https://skipcap.io/docs/recaptcha-python.md) and [Turnstile in Python](https://skipcap.io/docs/turnstile-python.md): the SDK calls, parameters, and errors step by step.
- [CAPTCHA in Node.js](https://skipcap.io/docs/captcha-nodejs.md): the official `skipcap` SDK in Node.js.

Before you build, check the [Supported CAPTCHA types](https://skipcap.io/en/capabilities) page: an endpoint being documented does not mean the feature is available.
