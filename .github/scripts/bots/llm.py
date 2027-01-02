import json
import sys
import time
import urllib.error
import urllib.request


def chat_completion(base_url, payload, api_key, name, timeout=60):
    """POST an OpenAI-compatible chat request and return the message text."""
    request = urllib.request.Request(
        base_url.rstrip("/") + "/chat/completions",
        data=json.dumps(payload).encode("utf-8"),
        headers={
            "Authorization": "Bearer " + api_key,
            "Content-Type": "application/json",
        },
        method="POST",
    )
    for attempt in range(3):
        try:
            with urllib.request.urlopen(request, timeout=timeout) as response:
                raw = response.read().decode("utf-8", "replace")
            result = json.loads(raw)
            message = result["choices"][0]["message"]
            text = message.get("content") or message.get("reasoning_content") or ""
            if text.strip():
                return text
            print(name + ": LLM returned empty content", file=sys.stderr)
            raise SystemExit(1)
        except (urllib.error.URLError, KeyError, IndexError, TypeError, ValueError) as exc:
            print("%s: attempt %d/3 failed: %s" % (name, attempt + 1, exc), file=sys.stderr)
            if attempt < 2:
                time.sleep(2 ** attempt)
    print(name + ": LLM request failed after 3 attempts", file=sys.stderr)
    raise SystemExit(1)
