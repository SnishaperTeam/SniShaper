#!/usr/bin/env bash
# Classify a failed CI job from its log as:
#   permanent - compile / test / lint / deterministic script failure, never retry
#   transient - runner, network, resource or toolchain-download failure, retryable
#   unknown   - no matching signature; treated as non-compilation and retryable
#
# Usage: classify-ci-failure.sh LOG_FILE
# Prints one line: "<verdict> <matched-line>" (matched line may be empty).
set -uo pipefail

log="${1:?usage: classify-ci-failure.sh LOG_FILE}"

# --- deterministic failures -------------------------------------------------
# A compile error or a real test failure is stable for a given commit; a re-run
# cannot change the outcome. Patterns are matched against the whole log, so a
# single hit anywhere classifies the job as permanent.

compile_re='error TS[0-9]+|TS[0-9]+: |undefined:|syntax error:|declared and not used|imported and not used|missing go.sum entry|no required module provides package|go: errors parsing|go: updates to go.mod needed|cannot use .* as .* in|not enough arguments in call|too many arguments in call|assignment mismatch|is not a type|has no field or method|undefined reference to|ld: |collect2: error|make: \*\*\*|CMake Error'

test_re='^--- FAIL:|^[[:space:]]*--- FAIL:|^FAIL[[:space:]]|^FAIL$|FAIL[[:space:]]+snishaper|AssertionError|Test Files[[:space:]]+.*[[:space:]]failed|Tests[[:space:]]+.*[[:space:]]failed|expected .* but got|vitest failed|npm ERR! test failed'

script_re='cross toolchain detected in a CI build|CLI binary missing|empty CLI version|no binary produced|soft-router armv7 binary is not 32-bit ARM|missing service key|one or more required CI jobs did not succeed|no NDK found under|CLI PE machine (is|is not)|not 32-bit ARM'

# npm dependency-resolution failures are deterministic (bad package / lock);
# registry timeouts are handled by the transient network patterns below.
npm_re='npm ERR! code E(USAGE|RESOLVE|INTEGRITY|NOTFOUND|404|JSONPARSE|MISSINGARG|LOCKFILE|INVALID|EUSAGE)|npm ERR! Missing:|npm ERR! Invalid:|npm ERR! peer dep missing|npm error code E(USAGE|RESOLVE|INTEGRITY|NOTFOUND|404|JSONPARSE|MISSINGARG|LOCKFILE|INVALID)'

permanent_re="${compile_re}|${test_re}|${script_re}|${npm_re}"

# --- transient failures -----------------------------------------------------
# Runner lifecycle, host resource exhaustion and remote-service faults. These
# are the cases the retry is meant for (e.g. macOS arm64 runner timeout).

runner_re='has exceeded the maximum execution time|The runner has been lost|runner .* was unexpectedly terminated|lost communication with the runner|No runner is available|no enabled runners online|Resource not available|The job running on runner|was canceled before it started|Job .* was canceled|Runner .* is offline'

resource_re='out of memory|OOM|Killed|signal: killed|exit code 137|no space left on device|Disk full|fork/exec .* resource temporarily unavailable|text file busy|device or resource busy'

network_re='connection reset by peer|Connection timed out|ETIMEDOUT|ECONNRESET|EAI_AGAIN|ENOTFOUND|EHOSTUNREACH|ECONNREFUSED|TLS handshake timeout|i/o timeout|network is unreachable|Could not resolve host|Temporary failure resolving|fatal: unable to access|error: RPC failed|the remote end hung up unexpectedly|502 Bad Gateway|503 Service Unavailable|504 Gateway Timeout|429 Too Many Requests|npm ERR! network|npm error network|error fetching|Failed to download|Unable to fetch|Could not fetch|error downloading|request failed with status|upstream connect error|Bad Gateway|Premature EOF|unexpected EOF|stream error:|incomplete download|download failed|Failed to fetch distribution'

transient_re="${runner_re}|${resource_re}|${network_re}"

# GitHub Actions echoes each shell command with an ANSI cyan prefix
# (ESC[36;1m ... ESC[0m). Those lines contain the literal script text,
# including `echo "::error::..."` arguments, so matching against them makes a
# successful step look like a permanent failure. Strip command echoes before
# classifying; the real diagnostic from the same echo still appears uncolored.
filtered_log="$(mktemp)"
trap 'rm -f "$filtered_log"' EXIT
grep -av $'\x1b\[36;1m' "$log" > "$filtered_log" || true

# Permanent wins: a log can contain both a compile error and a trailing network
# warning from a cleanup step, and compile errors must never be retried.
match="$(grep -Eim1 "${permanent_re}" "$filtered_log" || true)"
if [ -n "$match" ]; then
  printf 'permanent %s\n' "$match"
  exit 0
fi

match="$(grep -Eim1 "${transient_re}" "$filtered_log" || true)"
if [ -n "$match" ]; then
  printf 'transient %s\n' "$match"
  exit 0
fi

printf 'unknown\n'
