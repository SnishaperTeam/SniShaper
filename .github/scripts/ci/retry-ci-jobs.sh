#!/usr/bin/env bash
# Re-run failed jobs of a workflow run when the failure is transient and the
# retry budget is not exhausted. Called by .github/workflows/ci-retry.yml.
#
# Usage: retry-ci-jobs.sh RUN_ID
# Env:   GH_REPO (owner/repo), GH_TOKEN, MAX_RETRIES (default 3)
set -euo pipefail

run_id="${1:?usage: retry-ci-jobs.sh RUN_ID}"
max_retries="${MAX_RETRIES:-3}"
repo="${GH_REPO:?GH_REPO is required}"

script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
classifier="${script_dir}/classify-ci-failure.sh"
api="${GITHUB_API_URL:-https://api.github.com}"

run_json="$(gh api "repos/${repo}/actions/runs/${run_id}")"
attempt="$(jq -r '.run_attempt' <<<"$run_json")"
conclusion="$(jq -r '.conclusion // ""' <<<"$run_json")"

if [ "$conclusion" != "failure" ]; then
  echo "::notice::run ${run_id} concluded '${conclusion}', nothing to retry"
  exit 0
fi

if [ "$attempt" -gt "$max_retries" ]; then
  echo "::notice::run ${run_id} is on attempt ${attempt}; retry budget (${max_retries}) exhausted"
  exit 0
fi

jobs_json="$(gh api "repos/${repo}/actions/runs/${run_id}/jobs?per_page=100")"

# Only build/test jobs are eligible. Aggregator, bot and publish jobs are
# excluded: the `ci` aggregator always emits "one or more required CI jobs
# did not succeed" (a permanent signature), and re-running a publish job could
# repeat a release, label or merge. Re-running a build job also re-runs its
# dependents, so a publish that was skipped due to a failed build runs once
# after the build succeeds.
#
# Keep this list in sync with the job names in build.yml, release.yml and the
# core repository's build.yml (matrix names are matched by prefix).
# Aggregators and bots fail as a consequence of a leaf job and are harmless to
# re-run. Side-effect jobs are a hard veto: `gh run rerun --failed` reruns every
# failed job, so a failed publish must never enter a retry round.
readonly BENIGN_NAMES='ci|gate|mark CI running|Report CI result (syntax-bot)|bot-report'
readonly SIDE_EFFECT_NAMES='Publish Release|Winget submission|Build summary|release'

failed_jobs="$(jq -r '.jobs[] | select(.conclusion == "failure") | [.id, .name] | @tsv' <<<"$jobs_json")"

leaf_jobs=""
while IFS=$'\t' read -r job_id job_name; do
  [ -z "$job_id" ] && continue

  side_effect=0
  IFS='|' read -ra side_prefixes <<<"$SIDE_EFFECT_NAMES"
  for prefix in "${side_prefixes[@]}"; do
    if [[ "$job_name" == "$prefix"* ]]; then
      side_effect=1
      break
    fi
  done
  if [ "$side_effect" -eq 1 ]; then
    echo "::notice::vetoing retry of run ${run_id}: '${job_name}' has side effects"
    exit 0
  fi

  benign=0
  IFS='|' read -ra benign_prefixes <<<"$BENIGN_NAMES"
  for prefix in "${benign_prefixes[@]}"; do
    if [[ "$job_name" == "$prefix"* ]]; then
      benign=1
      break
    fi
  done
  if [ "$benign" -eq 1 ]; then
    echo "::notice::excluding '${job_name}' from classification (aggregator or bot)"
    continue
  fi

  leaf_jobs+="${job_id}"$'\t'"${job_name}"$'\n'
done <<<"$failed_jobs"

if [ -z "$leaf_jobs" ]; then
  echo "::notice::no failed leaf jobs in run ${run_id}; nothing to retry"
  exit 0
fi

permanent_job=""
transient_job=""
unknown_job=""

while IFS=$'\t' read -r job_id job_name; do
  [ -z "$job_id" ] && continue
  log_file="$(mktemp)"
  # Job logs are fetched with the Actions token over curl -L; the endpoint
  # 302-redirects to a pre-signed blob URL. No custom Accept header (415).
  if curl -fsSL --retry 3 --retry-delay 2 \
      -H "Authorization: Bearer ${GH_TOKEN}" \
      "${api}/repos/${repo}/actions/jobs/${job_id}/logs" \
      -o "$log_file" 2>/dev/null; then
    result="$("${classifier}" "$log_file")"
  else
    result="unknown"
  fi
  rm -f "$log_file"

  verdict="${result%% *}"
  detail="${result#* }"
  case "$verdict" in
    permanent)
      echo "::notice::job '${job_name}' failed deterministically: ${detail}"
      permanent_job="$job_name"
      ;;
    transient)
      echo "::notice::job '${job_name}' failed transiently: ${detail}"
      [ -z "$transient_job" ] && transient_job="$job_name"
      ;;
    *)
      # No compile/test signature: treat as a non-compilation failure and
      # allow a bounded retry, same as a positively identified transient one.
      echo "::notice::job '${job_name}' has an unrecognized, non-compilation failure"
      unknown_job="$job_name"
      ;;
  esac
done <<<"$leaf_jobs"

if [ -n "$permanent_job" ]; then
  echo "::notice::skipping retry of run ${run_id}: '${permanent_job}' has a deterministic failure"
  exit 0
fi

retry_reason="${transient_job:-${unknown_job}}"
echo "::notice::retrying failed jobs of run ${run_id} (attempt ${attempt} -> $((attempt + 1)), '${retry_reason}')"
gh run rerun "$run_id" --failed --repo "$repo"
