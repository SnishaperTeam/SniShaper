#!/usr/bin/env bash
# Deterministic tests for classify-ci-failure.sh. No network, no GitHub API.
set -euo pipefail

script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
classifier="${script_dir}/classify-ci-failure.sh"

tmpdir="$(mktemp -d)"
trap 'rm -rf "$tmpdir"' EXIT

failures=0
check() {
  local name="$1" want="$2" logfile="$3"
  local got
  got="$("${classifier}" "$logfile")"
  got="${got%% *}"
  if [ "$got" != "$want" ]; then
    echo "FAIL ${name}: got '${got}', want '${want}'"
    failures=$((failures + 1))
  else
    echo "PASS ${name}"
  fi
}

# GitHub Actions command echoes carry ESC[36;1m. A successful step that echoes
# an ::error:: string must not be classified as a deterministic failure; the
# real download error later in the log is transient.
printf '%b\n' \
  '2026-12-20T02:36:54Z \033[36;1m  echo "::error::no NDK found under $ANDROID_HOME/ndk"\033[0m' \
  '2026-12-20T02:53:33Z Attempt 1/1 failed. Reason: Premature EOF' \
  > "$tmpdir/echoed-error.log"
check "command echo is ignored" transient "$tmpdir/echoed-error.log"

# The actual diagnostic from the same echo, with no ANSI prefix, is permanent.
printf '%s\n' \
  '2026-12-20T02:36:54Z ::error::no NDK found under /usr/local/lib/android/sdk/ndk' \
  > "$tmpdir/real-ndk-error.log"
check "real NDK failure" permanent "$tmpdir/real-ndk-error.log"

printf '%s\n' 'error TS2322: Type mismatch' > "$tmpdir/tsc.log"
check "typescript error" permanent "$tmpdir/tsc.log"

printf '%s\n' '--- FAIL: TestFoo' > "$tmpdir/test.log"
check "go test failure" permanent "$tmpdir/test.log"

printf '%s\n' 'go: updates to go.mod needed' > "$tmpdir/gomod.log"
check "go.mod drift" permanent "$tmpdir/gomod.log"

printf '%s\n' '2026-12-20T02:53:33Z java.io.IOException: Premature EOF' > "$tmpdir/eof.log"
check "download truncation" transient "$tmpdir/eof.log"

printf '%s\n' '2026-12-20T02:53:33Z curl: (56) Recv failure: Connection reset by peer' > "$tmpdir/reset.log"
check "connection reset" transient "$tmpdir/reset.log"

printf '%s\n' 'nothing notable here' > "$tmpdir/unknown.log"
check "unknown is retryable" unknown "$tmpdir/unknown.log"

if [ "$failures" -ne 0 ]; then
  echo "classifier tests failed: ${failures}"
  exit 1
fi
echo "classifier tests passed"
