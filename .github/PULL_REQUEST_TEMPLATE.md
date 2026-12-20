## Why

<!-- One sentence with the goal. Link the issue, for example "Refs #123". -->

## What changed

<!-- List behavior changes and the main packages or directories touched. -->

## Verification

<!-- Check only what you ran. Add command output or the scenario you tested. -->

- [ ] `go vet -tags with_gvisor ./...`
- [ ] `go build -tags with_gvisor ./...`
- [ ] `go test -tags with_gvisor ./...`
- [ ] `cd frontend && npx tsc --noEmit`
- [ ] `cd frontend && npm test`

Manual checks, with OS and version. Write "not applicable" when none apply:

<!-- Proxy start and stop, system proxy toggle, TUN readiness, frontend state events. -->

## Risks and rollback

<!-- Compatibility impact, config migration, and manual recovery steps. Write "none" when there are none. -->

## Checklist

- [ ] Commits use English conventional-commit messages.
- [ ] New UI strings exist in zh, en, and ru.
- [ ] No keys, private certificates, or credentials are included.
