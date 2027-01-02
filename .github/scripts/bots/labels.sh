#!/usr/bin/env bash
# Create/update all CI/PR state and triage labels. Idempotent: gh label create
# --force updates color/description on re-run.
#
# Usage: labels.sh [REPO]
# Repo resolution order: argument > LABELS_REPO > GITHUB_REPOSITORY >
# SnishaperTeam/SniShaper.
set -euo pipefail

REPO="${1:-${LABELS_REPO:-${GITHUB_REPOSITORY:-SnishaperTeam/SniShaper}}}"

create_label() {
  gh label create "$1" \
    --repo "$REPO" \
    --color "$2" \
    --description "$3" \
    --force
}

# Names, colors and descriptions follow the label table in
# spec/ci-pr-bots-automation/plan.md.
create_label "ci-running"         "fbca04" "PR CI running (syntax-bot)"
create_label "ci-failed"          "d73a4a" "PR CI failed (syntax-bot)"
create_label "ci-passed"          "0e8a16" "PR CI passed (syntax-bot)"
create_label "syntax-review"      "1d76db" "CI result review completed (syntax-bot)"
create_label "reviewers-assigned" "5319e7" "Reviewers assigned (policy-bot)"
create_label "changes-requested"  "d93f0b" "Changes requested (CI failure or reviewer review)"
create_label "approved"           "0e8a16" "Approved by reviewer (policy-bot)"

# Issue/PR triage labels.
create_label "已批准" "0e8a16" "triage approved by issue triage bot"
create_label "Planted" "5319e7" "planned for follow-up"
create_label "impact:low" "0e8a16" "low impact"
create_label "impact:medium" "fbca04" "medium impact"
create_label "impact:high" "d93f0b" "high impact"
create_label "impact:critical" "d73a4a" "critical impact"
create_label "documentation" "0075ca" "documentation changes"
create_label "github_actions" "2088ff" "GitHub Actions workflow changes"
create_label "dependencies" "0366d6" "dependency updates"
create_label "javascript" "f1e05a" "JavaScript or TypeScript changes"
create_label "go" "00ADD8" "Go source changes"
create_label "platform:windows" "0078d4" "Windows platform changes"
create_label "platform:linux" "fcb101" "Linux platform changes"
create_label "platform:macos" "6e7781" "macOS platform changes"
create_label "platform:android" "3ddc84" "Android platform changes"
create_label "platform:cli" "8957e5" "CLI platform changes"
create_label "size:xs" "c2e0c6" "very small change"
create_label "size:s" "a7d7ab" "small change"
create_label "size:m" "fbca04" "medium change"
create_label "size:l" "f9d0c4" "large change"
create_label "risk:low" "0e8a16" "low review risk"
create_label "risk:medium" "fbca04" "medium review risk"
create_label "risk:high" "d93f0b" "high review risk"
create_label "needs-review" "d876e3" "needs reviewer attention"

echo "All CI/PR and triage labels ensured on ${REPO}."
