#!/usr/bin/env bash
set -euo pipefail

REPO="${GITHUB_REPOSITORY:-SnishaperTeam/SniShaper}"

create_label() {
  gh label create "$1" \
    --repo "$REPO" \
    --color "$2" \
    --description "$3" \
    --force
}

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

echo "triage labels ensured on ${REPO}."
