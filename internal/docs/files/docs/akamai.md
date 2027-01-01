# Solving Akamai Web checks in your HTTP session

When your HTTP client encounters Akamai Bot Manager checks (`sensor_v3`, `sbsd`, `interstitial`, or `sec_cpt`), pass the captured scripts or challenge parameters to `POST /api/solve` with type `akamai_web` while keeping requests, proxies, and cookies under your control.

## Supported families and session model

`akamai_web` generates the next challenge payload from the inputs your HTTP client captured for the current step. Set `material.family` to `sensor_v3`, `sbsd`, `interstitial`, or `sec_cpt`.

Every completed task returns a JSON-encoded string in `answer` carrying `payload`, `cookies`, optional `removed_cookies`, `next_context`, `captured_posts`, and optional `misses`. Your client applies those updates and sends follow-up requests through its own proxy and exact headers.

## What to capture from your session

Keep the request headers consistent with what the target site saw:

- The full `http(s)` target `page_url` and exact session `user_agent`, `accept_language`, and domain `cookies`.
- For script-driven flows (`sensor_v3`, `sbsd`, `interstitial`): pass `material.script_url` and ordered `{ src, code }` objects in `material.script_units` (or single `material.script` / `material.script_hash` when not using `material.context`).
- When a script calls auxiliary same-session subresources, pass up to 32 `{ url_contains, status, body, content_type? }` local HTTP responses in `material.xhr_overrides`.
- Optional `material.profile` (`mac159`, `mac154`, `win152`, `mac146`, `win146`, etc.). Script flows default to `mac154` when omitted; if you also send `user_agent` or `accept_language`, it must match that `profile` (or omit both headers to use the profile defaults).
- When the target responds with HTTP 428 JSON or HTTP 200/428 Challenge Validation HTML (`challenge="..."`), pass `material.family: "sec_cpt"` (`token`, `nonce`, `timestamp`, `difficulty`, `count` in `material.sec_cpt_challenge`, `cpu` omitted or `false`) and `material.sec_cpt_cookie`.
- Rate limits return `HTTP 429` (`ERROR_RATE_LIMIT`, carrying a `Retry-After` header in seconds when applicable, including on `GET /api/result`). Reduce request concurrency, back off before retrying, and honor `Retry-After` whenever present.
- Keep your exit IP/proxy, `page_url`, `material.script_url`, `material.profile`, `user_agent`, `accept_language`, and `material.client_ip` (present or omitted) identical across the target session and every `material.context` step (`180 s` lifetime, up to `8` steps); include `material.script_units` alongside `material.context`, and never pass `material.script` together with `material.context`.

## Request and response

Send `akamai_web` tasks to `POST /api/solve` for a direct `completed` or `failed` response, or submit via `POST /api/submit` and poll `GET /api/result` with `task_id` and `wait=60` until `status` is `completed` or `failed`.

- `Authorization: Bearer` (Required: Yes): Your API token from the dashboard.
- `type: "akamai_web"` (Required: Yes): Always `akamai_web`.
- `page_url` (Required: Yes for script flows; optional for `sec_cpt`): Full `http(s)` address of the protected page.
- `material.family` (Required: Yes): Required. Flow family: `sensor_v3`, `sbsd`, `interstitial` or `sec_cpt`.
- `user_agent` (Required: No): Optional, recommended. Exact `User-Agent` header of your HTTP client session.
- `accept_language` (Required: No): Optional, recommended. Exact `Accept-Language` header of your HTTP client session.
- `cookies` (Required: No): Optional. Object of current cookie name/value pairs held by your client for the domain.
- `material.profile` (Required: No): Optional. Supported preset browser header profile (`mac159`, `win152`, `mac146`, `win146`, etc.); must match `user_agent` and `accept_language` if set.
- `material.script_units` (Required: No): Optional. Ordered array of `{ src, code }` script units captured from the page when scripts span multiple tags or dynamic chunks.
- `material.xhr_overrides` (Required: No): Optional. Up to 32 `{ url_contains, status, body, content_type? }` local HTTP responses when the script expects a synchronous or subresource endpoint response.
- `material.script` (Required: No): Optional. Raw inline/external JavaScript source when sending a single script instead of `script_units`, `script_hash` or `context`.
- `material.script_hash` (Required: No): Optional. 64-character lowercase SHA-256 digest returned by an earlier step to reuse the same script source.
- `material.script_url` (Required: Yes for script flows): Required for script flows. Full `http(s)` URL of the challenge script.
- `material.context` (Required: No): Optional. Opaque continuation token (`next_context`) returned by the previous step of the same flow.
- `material.abck` (Required: No): Optional. Current `_abck` cookie value (or empty string to signal removal).
- `material.bmsz` (Required: No): Optional. Current `bm_sz` cookie value (or empty string to signal removal).
- `material.sbsd_o` (Required: No): Optional. Current `sbsd_o` cookie value (or empty string to signal removal).
- `material.uuid` (Required: No): Optional. Script UUID parameter captured from the page.
- `material.client_ip` (Required: No): Optional. Client egress IPv4 or IPv6 address associated with your session.

### POST /api/solve

```sh
curl https://api.skipcap.io/api/solve \
  -H "Authorization: Bearer YOUR_API_TOKEN" \
  -H "Content-Type: application/json" \
  -d '{
    "type": "akamai_web",
    "page_url": "https://example.com/login",
    "user_agent": "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/159.0.0.0 Safari/537.36",
    "accept_language": "en-US,en;q=0.9",
    "cookies": {
      "bm_sz": "example-bm-sz"
    },
    "material": {
      "family": "sensor_v3",
      "profile": "mac159",
      "script_url": "https://example.com/akam/sensor.js",
      "script_units": [
        {
          "src": "https://example.com/akam/sensor.js",
          "code": "/* site challenge script */"
        }
      ],
      "xhr_overrides": [
        {
          "url_contains": "/aux/config",
          "status": 200,
          "body": "ok",
          "content_type": "text/plain"
        }
      ]
    }
  }'
```

```json
{
  "task_id": "20261020153045.123456789",
  "status": "completed",
  "answer": "{\"payload\":\"2;1;0;...sensor-payload...\",\"next_context\":\"step-context-token\",\"step\":1,\"cookies\":{\"_abck\":\"updated-abck-cookie\"},\"misses\":[]}",
  "billing": {
    "charged": true
  }
}
```

### GET /api/result

```sh
curl "https://api.skipcap.io/api/result?task_id=20261020153045.123456789&wait=60" \
  -H "Authorization: Bearer YOUR_API_TOKEN"
```

```json
{
  "task_id": "20261020153045.123456789",
  "status": "completed",
  "answer": "{\"payload\":\"2;1;0;...sensor-payload...\",\"next_context\":\"step-context-token\",\"step\":1,\"cookies\":{\"_abck\":\"updated-abck-cookie\"},\"misses\":[]}",
  "billing": {
    "charged": true
  }
}
```

## Apply the step answer

Parse `answer` from JSON, update your session cookie jar from `cookies` (and drop `removed_cookies`), execute `captured_posts` (or POST raw `payload`) with the same HTTP session, exit IP/proxy, `User-Agent`, and `Accept-Language`, and check optional `misses` if you need to add subresource entries to `material.xhr_overrides`:

1. Parse `answer` as JSON to inspect `payload`, `cookies`, `next_context`, `captured_posts`, and optional `misses` (unmatched auxiliary subresource URLs that you can supply via `material.xhr_overrides`).
2. Update your HTTP client cookie jar with any values returned in `cookies` (and drop any named in `removed_cookies`).
3. Send each captured request in `captured_posts` (or POST raw `payload`) to the target endpoint through the same HTTP session, proxy/exit IP, `user_agent` and `accept_language` used to fetch the page.
4. If the target requires multiple follow-up requests, pass `next_context` as `material.context` alongside updated cookies and the same `material.script_units` (never send `material.script` with `material.context` after step 1), keeping `page_url`, `script_url`, `profile`, `user_agent`, `accept_language` and `client_ip` identical across steps (each `next_context` lives 180 s, up to 8 steps).

```js
// Parse answer JSON, update cookies, and replay captured_posts (or POST payload)
const result = JSON.parse(answer);
for (const post of result.captured_posts ?? []) {
  await session.fetch(post.url, { method: post.method, headers: post.headers, body: post.body });
}
nextContext = result.next_context; // reuse exact same script_units on follow-up step
```

## Complete examples in Python

The first program extracts real `<script>` units in a `curl_cffi` TLS session (`impersonate="chrome146"` paired with `profile="mac146"`), calls `SkipCap().akamai_web(...)`, applies updated cookies, and POSTs `captured_posts` (or `payload`) back through the same session.

Export `SKIPCAP_API_KEY`, replace `TARGET_URL` and optional `xhr_overrides` for your target, inspect `answer.get('misses')` for unmatched subresources, and continue multi-step flows with `answer['next_context']` and the same `script_units` (never `script`):

```sh
python3 -m pip install skipcap curl-cffi
```

```python
"""Solve Akamai Web sensor/SBSD steps (with optional xhr_overrides) using the SkipCap SDK."""

import json
import re
import time
from html import unescape
from urllib.parse import urljoin, urlparse

from curl_cffi import requests as cffi_requests
from skipcap import (
    AkamaiMaterial,
    AkamaiScriptUnit,
    AkamaiXhrOverride,
    InsufficientBalanceError,
    RateLimitError,
    SkipCap,
    SkipCapError,
    TaskFailedError,
)

TARGET_URL = "https://example.com/login"
PROFILE = "mac146"
USER_AGENT = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/146.0.0.0 Safari/537.36"
ACCEPT_LANGUAGE = "en-US,en;q=0.9"
SCRIPT_TAG_RE = re.compile(r"<script\b([^>]*)>(.*?)</script>", re.IGNORECASE | re.DOTALL)
SRC_ATTR_RE = re.compile(r"""\bsrc\s*=\s*(?:"([^"]+)"|'([^']+)'|([^\s>]+))""", re.IGNORECASE)
CHALLENGE_PATH_RE = re.compile(r"/(?:akam|_sec|[A-Za-z0-9_-]{4,}/[A-Za-z0-9_-]{4,})/")


def session_cookies(session: cffi_requests.Session, target_url: str) -> dict[str, str]:
    host = (urlparse(target_url).hostname or "").lower()
    out: dict[str, str] = {}
    for cookie in getattr(session.cookies, "jar", ()):
        domain = str(getattr(cookie, "domain", "") or "").lstrip(".").lower()
        if not domain or host == domain or host.endswith("." + domain):
            out[str(cookie.name)] = str(cookie.value)
    return out


def apply_answer_cookies(
    session: cffi_requests.Session,
    target_url: str,
    answer: dict[str, object],
) -> None:
    host = (urlparse(target_url).hostname or "").lower()
    jar = getattr(session.cookies, "jar", None)

    def matching_cookies(cookie_name: str) -> list[object]:
        hits: list[object] = []
        for cookie in list(jar or ()):
            domain = str(getattr(cookie, "domain", "") or "").lstrip(".").lower()
            if getattr(cookie, "name", None) == cookie_name and (
                not domain or host == domain or host.endswith("." + domain)
            ):
                hits.append(cookie)
        return hits

    for name in answer.get("removed_cookies") or []:
        cname = str(name)
        for cookie in matching_cookies(cname):
            try:
                if jar is not None and hasattr(jar, "clear"):
                    jar.clear(getattr(cookie, "domain", ""), getattr(cookie, "path", "/"), cname)
            except Exception:
                pass
    for name, value in (answer.get("cookies") or {}).items():
        cname = str(name)
        existing = matching_cookies(cname)
        target_domain = str(getattr(existing[0], "domain", "") or host) if existing else host
        session.cookies.set(cname, str(value), domain=target_domain)


def collect_script_units(
    session: cffi_requests.Session,
    page_url: str,
    html_text: str,
) -> tuple[str, list[AkamaiScriptUnit]]:
    origin = f"{urlparse(page_url).scheme}://{urlparse(page_url).netloc}"
    units: list[AkamaiScriptUnit] = []
    primary_script_url = ""
    fallback_script_url = ""
    fetched: dict[str, str] = {}

    for match in SCRIPT_TAG_RE.finditer(html_text):
        attrs, inline_body = match.group(1), match.group(2)
        src_match = SRC_ATTR_RE.search(attrs)
        if src_match:
            raw_src = unescape(src_match.group(1) or src_match.group(2) or src_match.group(3) or "")
            script_url = urljoin(page_url, raw_src)
            if not script_url.startswith(origin + "/") or not CHALLENGE_PATH_RE.search(script_url):
                continue
            if script_url not in fetched:
                script_res = session.get(script_url, timeout=30)
                script_res.raise_for_status()
                fetched[script_url] = script_res.text
            if not primary_script_url and "?v=" not in script_url:
                primary_script_url = script_url
            if not fallback_script_url:
                fallback_script_url = script_url
            units.append(AkamaiScriptUnit(src=script_url, code=fetched[script_url]))
        elif inline_body.strip():
            units.append(AkamaiScriptUnit(src="", code=inline_body))

    resolved_url = primary_script_url or fallback_script_url
    if not resolved_url or not units:
        raise RuntimeError("Could not locate challenge script URL on the target page")
    return resolved_url, units


def submit_captured_posts(
    session: cffi_requests.Session,
    page_url: str,
    script_url: str,
    answer: dict[str, object],
) -> int:
    origin = f"{urlparse(page_url).scheme}://{urlparse(page_url).netloc}"
    posts = [
        p for p in (answer.get("captured_posts") or [])
        if isinstance(p, dict)
        and str(p.get("method") or "").upper() in ("POST", "BEACON")
        and p.get("body")
    ]
    if not posts and answer.get("payload"):
        posts = [{"method": "POST", "url": script_url, "body": str(answer["payload"])}]

    last_status = 0
    for post in posts:
        target = urljoin(page_url, str(post.get("url") or script_url))
        if not target.startswith(origin + "/"):
            raise RuntimeError(f"Refusing cross-origin post URL: {target}")
        headers = {
            str(k): str(v)
            for k, v in (post.get("headers") or {}).items()
            if str(k).lower() not in ("cookie", "host", "content-length", "user-agent", "accept-language")
        }
        lower_keys = {k.lower() for k in headers}
        if "content-type" not in lower_keys:
            headers["Content-Type"] = "text/plain;charset=UTF-8"
        if "origin" not in lower_keys:
            headers["Origin"] = origin
        if "referer" not in lower_keys:
            headers["Referer"] = page_url
        res = session.post(
            target,
            data=str(post["body"]).encode("utf-8"),
            headers=headers,
            timeout=30,
            allow_redirects=False,
        )
        last_status = res.status_code
    return last_status


def solve_step_with_backoff(client: SkipCap, **kwargs: object) -> dict[str, object]:
    for attempt in range(3):
        try:
            solution = client.akamai_web(**kwargs)  # type: ignore[arg-type]
            return json.loads(solution.answer)
        except InsufficientBalanceError as err:
            raise SystemExit(f"Top up your balance before continuing: {err}") from err
        except RateLimitError as err:
            if attempt == 2:
                raise
            pause = getattr(err, "retry_after", None) or 2
            time.sleep(min(float(pause), 60.0))
        except TaskFailedError as err:
            failure = getattr(err, "akamai_failure", None)
            if failure and failure.retryable and attempt < 2:
                time.sleep(1.5)
                continue
            raise RuntimeError(f"Akamai task failed ({err.code}, task_id={err.task_id})") from err
        except SkipCapError as err:
            raise RuntimeError(f"SkipCap error: {err}") from err
    raise RuntimeError("Exceeded Akamai step retries")


def main() -> None:
    if (urlparse(TARGET_URL).hostname or "").lower() == "example.com":
        raise SystemExit("Replace TARGET_URL with a real Akamai-protected page URL before running")

    with cffi_requests.Session(impersonate=PROFILE.replace("mac", "chrome")) as session:
        session.headers.update({"User-Agent": USER_AGENT, "Accept-Language": ACCEPT_LANGUAGE})

        page = session.get(TARGET_URL, timeout=30)
        script_url, script_units = collect_script_units(session, TARGET_URL, page.text)

        # Optional: prefetch subresources your target expects and pass them in xhr_overrides:
        xhr_overrides: list[AkamaiXhrOverride] = []

        with SkipCap() as client:  # reads SKIPCAP_API_KEY from the environment
            answer = solve_step_with_backoff(
                client,
                page_url=TARGET_URL,
                user_agent=USER_AGENT,
                accept_language=ACCEPT_LANGUAGE,
                cookies=session_cookies(session, TARGET_URL),
                material=AkamaiMaterial(
                    family="sensor_v3",
                    profile=PROFILE,
                    script_url=script_url,
                    script_units=script_units,
                    xhr_overrides=xhr_overrides or None,
                    timer_ticks=128,
                    mouse_rounds=2,
                ),
            )
            apply_answer_cookies(session, TARGET_URL, answer)
            post_status = submit_captured_posts(session, TARGET_URL, script_url, answer)

            last_answer = answer
            # Follow-up transition (up to 8 steps, 180 s lifetime):
            # Pass next_context alongside the EXACT same script_units, never material.script.
            abck = session_cookies(session, TARGET_URL).get("_abck", "")
            if answer.get("next_context") and "~0~" not in abck:
                step2 = solve_step_with_backoff(
                    client,
                    page_url=TARGET_URL,
                    user_agent=USER_AGENT,
                    accept_language=ACCEPT_LANGUAGE,
                    cookies=session_cookies(session, TARGET_URL),
                    material=AkamaiMaterial(
                        family="sensor_v3",
                        profile=PROFILE,
                        script_url=script_url,
                        context=str(answer["next_context"]),
                        script_units=script_units,
                        xhr_overrides=xhr_overrides or None,
                        timer_ticks=128,
                        mouse_rounds=2,
                    ),
                )
                apply_answer_cookies(session, TARGET_URL, step2)
                post_status = submit_captured_posts(session, TARGET_URL, script_url, step2)
                last_answer = step2

        final_res = session.get(TARGET_URL, timeout=30)
        print("POST status:", post_status, "Final page HTTP:", final_res.status_code)
        if last_answer.get("misses"):
            print("Add xhr_overrides for:", last_answer["misses"])


if __name__ == "__main__":
    main()
```

### Solving HTTP 200/428 sec_cpt proof-of-work

When the target responds with HTTP 428 JSON or an HTTP 200/428 Challenge Validation HTML page (`challenge="<base64>"`) containing `sec_cpt` parameters (`token`, `nonce`, `timestamp`, `difficulty`, `count`, plus optional `chlg_duration`/`duration`) and the `sec_cpt` cookie, send `family: "sec_cpt"`, wait the challenge duration if specified, POST `payload` verbatim with `Content-Type: text/plain;charset=UTF-8` to the same-origin verify endpoint, then call `GET /_sec/cp_challenge/verify` and retry any follow-up rounds:

```python
"""Solve Akamai sec_cpt challenges end-to-end (HTTP 428 JSON or HTTP 200/428 Challenge HTML)."""

import base64
import json
import re
import time
from html import unescape
from urllib.parse import urljoin, urlparse

from curl_cffi import requests as cffi_requests
from skipcap import AkamaiMaterial, AkamaiSecCptChallenge, SkipCap

TARGET_URL = "https://example.com/login"
USER_AGENT = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/146.0.0.0 Safari/537.36"
ACCEPT_LANGUAGE = "en-US,en;q=0.9"
HTML_DURATION_RE = re.compile(
    r"""(?:data-duration=["']?(\d+)|sessionStorage\.setItem\(["']data-duration["']\s*,\s*(\d+)\)|(?:chlg_duration|duration)[^0-9]*(\d+(?:\.\d+)?))"""
)
CHALLENGE_B64_RE = re.compile(r"""challenge=["']([^"']+)["']""")
VERIFY_INPUT_RE = re.compile(r"""name=["']verify-url["'][^>]+value=["']([^"']+)["']""")


def session_cookies(session: cffi_requests.Session, target_url: str) -> dict[str, str]:
    host = (urlparse(target_url).hostname or "").lower()
    out: dict[str, str] = {}
    for cookie in getattr(session.cookies, "jar", ()):
        domain = str(getattr(cookie, "domain", "") or "").lstrip(".").lower()
        if not domain or host == domain or host.endswith("." + domain):
            out[str(cookie.name)] = str(cookie.value)
    return out


def _normalize_verify_rel(raw_rel: str) -> str:
    rel = unescape(raw_rel).strip()
    if rel and not rel.startswith(("http://", "https://", "/")):
        return "/" + rel
    return rel or "/_sec/verify?provider=crypto"


def parse_sec_cpt_challenge(
    status_code: int,
    body_text: str,
) -> tuple[dict[str, object] | None, float, str]:
    if status_code not in (200, 428):
        return None, 0.0, ""
    raw = (body_text or "").lstrip("\ufeff")

    # 1) API HTTP 428 JSON payload.
    try:
        obj = json.loads(raw)
    except json.JSONDecodeError:
        obj = None
    if isinstance(obj, dict) and obj.get("token") and obj.get("nonce"):
        provider = str(obj.get("provider") or "").strip().lower()
        if provider and provider != "crypto":
            return None, 0.0, ""
        raw_wait = obj.get("chlg_duration", obj.get("duration", 0))
        wait_s = max(0.0, min(float(raw_wait or 0), 30.0))
        verify_rel = _normalize_verify_rel(str(obj.get("verify_url") or "/_sec/verify?provider=crypto"))
        return obj, wait_s, verify_rel

    # 2) HTML Challenge Validation (delivered on HTTP 200 or HTTP 428 via challenge="<base64>").
    dur_m = HTML_DURATION_RE.search(raw)
    wait_s = max(0.0, min(float(next((g for g in dur_m.groups() if g), 0.0)) if dur_m else 0.0, 30.0))
    b64_m = CHALLENGE_B64_RE.search(raw)
    if b64_m:
        raw_b64 = unescape(b64_m.group(1)).strip()
        try:
            decoded = base64.b64decode(raw_b64 + "=" * ((-len(raw_b64)) % 4)).decode("utf-8", errors="replace")
            ch_obj = json.loads(decoded)
        except (ValueError, json.JSONDecodeError):
            ch_obj = None
        if isinstance(ch_obj, dict) and ch_obj.get("token") and ch_obj.get("nonce"):
            provider = str(ch_obj.get("provider") or "").strip().lower()
            if provider and provider != "crypto":
                return None, 0.0, ""
            if wait_s <= 0.0 and ch_obj.get("duration"):
                wait_s = max(0.0, min(float(ch_obj["duration"]), 30.0))
            raw_verify = ch_obj.get("verify_url")
            if not raw_verify:
                vu_m = VERIFY_INPUT_RE.search(raw)
                raw_verify = vu_m.group(1) if vu_m else "/_sec/verify?provider=crypto"
            return ch_obj, wait_s, _normalize_verify_rel(str(raw_verify))

    # 3) Inline challenge attribute/JSON fallback.
    token_m = re.search(r'"token"\s*:\s*"([^"]+)"|data-token="([^"]+)"', raw)
    nonce_m = re.search(r'"nonce"\s*:\s*"([^"]+)"|data-nonce="([^"]+)"', raw)
    ts_m = re.search(r'"timestamp"\s*:\s*(\d+)|data-timestamp="(\d+)"', raw)
    diff_m = re.search(r'"difficulty"\s*:\s*(\d+)|data-difficulty="(\d+)"', raw)
    count_m = re.search(r'"count"\s*:\s*(\d+)|data-count="(\d+)"', raw)
    if token_m and nonce_m and ts_m and diff_m and count_m:
        verify_m = re.search(r"""["']([^"']*/_sec/verify[^"']*)["']""", raw)
        challenge: dict[str, object] = {
            "token": token_m.group(1) or token_m.group(2),
            "nonce": nonce_m.group(1) or nonce_m.group(2),
            "timestamp": int(ts_m.group(1) or ts_m.group(2)),
            "difficulty": int(diff_m.group(1) or diff_m.group(2)),
            "count": int(count_m.group(1) or count_m.group(2)),
        }
        return challenge, wait_s, _normalize_verify_rel(verify_m.group(1) if verify_m else "/_sec/verify?provider=crypto")

    if status_code == 428:
        raise RuntimeError("Response is HTTP 428 without parseable sec_cpt challenge fields")
    return None, 0.0, ""


def fetch_with_sec_cpt(
    target_url: str,
    headers: dict[str, str] | None = None,
    max_rounds: int = 3,
) -> cffi_requests.Response:
    origin = f"{urlparse(target_url).scheme}://{urlparse(target_url).netloc}"
    req_headers = {"User-Agent": USER_AGENT, "Accept-Language": ACCEPT_LANGUAGE, **(headers or {})}

    with cffi_requests.Session(impersonate="chrome146") as session:
        session.headers.update(req_headers)
        response = session.get(target_url, timeout=30, allow_redirects=False)

        with SkipCap() as client:  # reads SKIPCAP_API_KEY from the environment
            for _ in range(max_rounds):
                ch_obj, wait_s, verify_rel = parse_sec_cpt_challenge(response.status_code, response.text)
                if ch_obj is None:
                    return response

                started = time.monotonic()
                cookies = session_cookies(session, target_url)
                raw_timeout = ch_obj.get("timeout")
                timeout_ms = max(0, min(int(raw_timeout), 5000)) if isinstance(raw_timeout, int) else None
                solution = client.akamai_web(
                    page_url=target_url,
                    user_agent=req_headers["User-Agent"],
                    accept_language=req_headers["Accept-Language"],
                    cookies=cookies,
                    material=AkamaiMaterial(
                        family="sec_cpt",
                        sec_cpt_challenge=AkamaiSecCptChallenge(
                            token=str(ch_obj["token"]),
                            nonce=str(ch_obj["nonce"]),
                            timestamp=int(ch_obj["timestamp"]),  # type: ignore[arg-type]
                            difficulty=int(ch_obj["difficulty"]),  # type: ignore[arg-type]
                            count=int(ch_obj["count"]),  # type: ignore[arg-type]
                            timeout_ms=timeout_ms,
                            duration_sec=int(wait_s),
                        ),
                        sec_cpt_cookie=str(cookies.get("sec_cpt") or ""),
                    ),
                )

                solved = json.loads(solution.answer)
                # Send solved["payload"] verbatim as text/plain; do NOT re-serialize via json=.
                payload_str = str(solved["payload"])
                remaining_wait = wait_s - (time.monotonic() - started)
                if remaining_wait > 0:
                    time.sleep(min(remaining_wait, 30.0))

                verify_url = urljoin(target_url, verify_rel)
                confirm_url = urljoin(target_url, "/_sec/cp_challenge/verify")
                if not (verify_url.startswith(origin + "/") and confirm_url.startswith(origin + "/")):
                    raise RuntimeError("Cross-origin sec_cpt verification URL rejected")

                session.post(
                    verify_url,
                    data=payload_str.encode("utf-8"),
                    headers={"Content-Type": "text/plain;charset=UTF-8", "Origin": origin, "Referer": target_url},
                    timeout=30,
                    allow_redirects=False,
                )
                session.get(
                    confirm_url,
                    headers={"Referer": target_url},
                    timeout=30,
                    allow_redirects=False,
                )
                response = session.get(target_url, timeout=30, allow_redirects=True)

        return response


def main() -> None:
    if (urlparse(TARGET_URL).hostname or "").lower() == "example.com":
        raise SystemExit("Replace TARGET_URL with a real Akamai-protected page URL before running")
    final = fetch_with_sec_cpt(TARGET_URL)
    print("Final HTTP:", final.status_code, "bytes:", len(final.content))


if __name__ == "__main__":
    main()
```

## Errors and what to do

Invalid fields (such as missing `material`, missing `page_url` / `material.script_url` on script flows, unknown `material.family`, or mismatched `profile`) return HTTP 422 before creating a task. Failed solves return structured details without charging your balance; every code is in [Troubleshooting](https://skipcap.io/docs/troubleshooting.md).

- [`missing_akamai_params`](https://skipcap.io/docs/errors/missing_akamai_params.md): `material` (`family` and its matching inputs) is missing, or `page_url` / `material.script_url` is missing for a script flow.
- [`unsupported_flow_family`](https://skipcap.io/docs/errors/unsupported_flow_family.md): `material.family` is not one of `sensor_v3`, `sbsd`, `interstitial` or `sec_cpt`.
- [`invalid_params`](https://skipcap.io/docs/errors/invalid_params.md): A field in the request or `material` failed validation (for example mismatched `profile`, malformed `xhr_overrides` or oversized input).
- [`akamai_not_configured`](https://skipcap.io/docs/errors/akamai_not_configured.md): Akamai Web solving is currently unavailable. Check [Supported CAPTCHA types](https://skipcap.io/en/capabilities) or contact support with the request ID.
- [`akamai_error`](https://skipcap.io/docs/errors/akamai_error.md): The task failed to build an answer from the supplied inputs. Unsolved tasks are not charged (`billing.charged` is `false`).
- [`solver_deadline_exceeded`](https://skipcap.io/docs/errors/solver_deadline_exceeded.md): Solving exceeded the step time limit before finishing. Trim or verify inputs and send a new task.
- [`invalid_page_url`](https://skipcap.io/docs/errors/invalid_page_url.md): `page_url` or `material.script_url` is malformed or not a valid `http(s)` URL without userinfo.
- [`akamai_context_expired`](https://skipcap.io/docs/errors/akamai_context_expired.md): The `material.context` token expired after its 180 s lifetime. Start a new chain from step 1.
- [`akamai_context_invalid`](https://skipcap.io/docs/errors/akamai_context_invalid.md): The `material.context` token failed session checks (`page_url`, `script_url`, `profile`, `user_agent`, `accept_language`, `client_ip`) or reached 8 steps. Keep fields identical or restart from step 1.
- [`akamai_script_unavailable`](https://skipcap.io/docs/errors/akamai_script_unavailable.md): The script for `material.script_hash` or bare `material.context` is unavailable. Send `material.script` or include `material.script_units` with `material.context`.
- [`runtime_failed`](https://skipcap.io/docs/errors/runtime_failed.md): The task did not produce an answer for this input set; send a new task. Unsolved tasks are not charged.
- [`missing_auth`](https://skipcap.io/docs/errors/missing_auth.md): The request has no `Authorization` header. Send `Authorization: Bearer YOUR_API_TOKEN` with your token from the dashboard.
- [`invalid_api_key`](https://skipcap.io/docs/errors/invalid_api_key.md): The API token is not accepted. Copy it from the dashboard again or create a new one.
- [`ERROR_RATE_LIMIT`](https://skipcap.io/docs/errors/ERROR_RATE_LIMIT.md): Too many requests. Pause, then send the request again, and make the pause longer after each attempt.
- [`no_slot_available`](https://skipcap.io/docs/errors/no_slot_available.md): The task could not be accepted right now. Send it again after a pause.
- [`internal_error`](https://skipcap.io/docs/errors/internal_error.md): Server error. Send the request again after a pause; if it repeats, write to support with the `X-Request-ID` of the response.

## Related pages

- [Akamai Bot Manager](https://skipcap.io/en/captcha-solver-api/akamai): field tables for sensor and sec_cpt, FAQ, and examples in cURL, Python, JavaScript, Go, and Rust.
- [POST /api/solve](https://skipcap.io/en/docs/api-reference/solve) and [GET /api/result](https://skipcap.io/en/docs/api-reference/getResult) in the API reference.
- [AWS WAF guide](https://skipcap.io/docs/aws-waf.md): handling `aws-waf-token` with your proxy and matching `User-Agent`.

Before you build, check the [Supported CAPTCHA types](https://skipcap.io/en/capabilities) page: an endpoint being documented does not mean the feature is available.
