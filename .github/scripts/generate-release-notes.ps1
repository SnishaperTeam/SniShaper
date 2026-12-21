param(
    [Parameter(Mandatory = $true)][string]$RepoRoot,
    [Parameter(Mandatory = $true)][string]$Version,
    [Parameter(Mandatory = $true)][string]$Channel,
    [Parameter(Mandatory = $false)][string]$PrereleaseSuffix = "",
    [Parameter(Mandatory = $false)][string]$PreviousTag = "",
    [Parameter(Mandatory = $true)][string]$OutputPath,
    [Parameter(Mandatory = $false)][string]$OllamaUrl = "http://127.0.0.1:11434",
    [Parameter(Mandatory = $false)][string]$OllamaModel = "qwen3.5:2b",
    [Parameter(Mandatory = $false)][string]$LlmApiKey = "",
    [Parameter(Mandatory = $false)][ValidateSet('external', 'ollama')][string]$LlmPriority = "external",
    [Parameter(Mandatory = $false)][string]$LlmModel = "poolside/laguna-xs-2.1",
    [Parameter(Mandatory = $false)][string]$LlmBaseUrl = "https://integrate.api.nvidia.com/v1",
    [Parameter(Mandatory = $false)][int]$LlmMaxTokens = 2000,
    [Parameter(Mandatory = $false)][int]$LlmMaxCommits = 80,
    [Parameter(Mandatory = $false)][string]$CoreRepo = "SnishaperTeam/snishaper-core"
)

if (-not $LlmApiKey -and $env:LLM_API_KEY) { $LlmApiKey = $env:LLM_API_KEY }
if (-not $PSBoundParameters.ContainsKey('LlmModel') -and $env:LLM_MODEL) { $LlmModel = $env:LLM_MODEL }
if (-not $PSBoundParameters.ContainsKey('LlmBaseUrl') -and $env:LLM_BASE_URL) { $LlmBaseUrl = $env:LLM_BASE_URL }
if (-not $PSBoundParameters.ContainsKey('LlmPriority') -and $env:LLM_PRIORITY -in @('external', 'ollama')) { $LlmPriority = $env:LLM_PRIORITY }
if (-not $PSBoundParameters.ContainsKey('OllamaModel') -and $env:OLLAMA_MODEL) { $OllamaModel = $env:OLLAMA_MODEL }
if (-not $PSBoundParameters.ContainsKey('OllamaUrl') -and $env:OLLAMA_URL) { $OllamaUrl = $env:OLLAMA_URL }

$ErrorActionPreference = 'Stop'
try {
    [Console]::OutputEncoding = [System.Text.Encoding]::UTF8
    $OutputEncoding = [System.Text.Encoding]::UTF8
} catch {
    Write-Host "[release-notes] warning: failed to set UTF-8 console encoding"
}
Set-Location $RepoRoot

$channelLabel = switch ($Channel) {
    'beta' { 'Beta' }
    'alpha' { 'Alpha' }
    'rc' { 'Release Candidate' }
    default { 'Release' }
}

Write-Host "[release-notes] Channel=$Channel Version=$Version Suffix=$PrereleaseSuffix PrevTag=$PreviousTag"

if ($PrereleaseSuffix) {
    $displayVersion = "$Version-$PrereleaseSuffix"
} else {
    $displayVersion = $Version
}

if ($PreviousTag) {
    $range = "$PreviousTag..HEAD"
    $rangeDesc = "Changes since the previous stable release tag $PreviousTag"
} else {
    $range = "HEAD"
    $rangeDesc = "First release: all commits included"
}
Write-Host "[release-notes] Commit range: $range"

$gitLog = git log --pretty=format:"%h%x09%s%x09%an%x09%ae" $range 2>&1
if ($LASTEXITCODE -ne 0) {
    throw "git log failed: $gitLog"
}

$lines = ($gitLog | Out-String) -split "`r?`n"

function Get-CommitGroup {
    param([string]$Subject)
    if ($Subject -match '^feat(\(.+\))?:') { return 'feat' }
    if ($Subject -match '^fix(\(.+\))?:') { return 'fix' }
    if ($Subject -match '^perf(\(.+\))?:') { return 'perf' }
    if ($Subject -match '^refactor(\(.+\))?:') { return 'refactor' }
    if ($Subject -match '^docs(\(.+\))?:') { return 'docs' }
    if ($Subject -match '^(build|ci)(\(.+\))?:') { return 'build' }
    if ($Subject -match '^test(\(.+\))?:') { return 'test' }
    return 'other'
}

function Test-SummaryShape {
    param([string]$Text)
    $reason = $null
    if ([string]::IsNullOrWhiteSpace($Text)) {
        $reason = 'empty output'
    } else {
        $body = (($Text -split "`n") | Where-Object { $_ -notmatch '^\s*#{1,6}\s' }) -join "`n"
        $bodyLen = $body.Trim().Length
        $headings = ([regex]::Matches($Text, '(?m)^#{2,3} \S')).Count
        $items = ([regex]::Matches($Text, '(?m)^\s*(?:[-*\u2022]|\d+[.)])\s+\S')).Count
        if ($headings -lt 1) { $reason = 'no Markdown category heading' }
        elseif ($bodyLen -lt 200) { $reason = "content too short ($bodyLen chars after headings)" }
        elseif ($items -gt 120) { $reason = "$items list items exceed the 120 limit" }
    }
    if (-not $reason) { return $true }
    Write-Host "::warning::summary rejected: $reason"
    $head = $Text -replace '\s+', ' '
    if ($head.Length -gt 300) { $head = $head.Substring(0, 300) }
    Write-Host "[release-notes] Rejected output head: $head"
    return $false
}

$groups = @{
    feat     = @()
    fix      = @()
    docs     = @()
    refactor = @()
    perf     = @()
    build    = @()
    test     = @()
    other    = @()
}
$totalCommits = 0
$commitList = @()

foreach ($line in $lines) {
    if ([string]::IsNullOrWhiteSpace($line)) { continue }
    $parts = @($line -split "`t")
    if ($parts.Count -lt 4) { continue }
    $hash = $parts[0]
    # The last two fields are the author name and email; a commit subject may
    # itself contain tabs, so everything between belongs to the subject.
    $subject = (($parts[1..($parts.Count - 3)]) -join ' ').Trim()
    $totalCommits++

    $key = Get-CommitGroup -Subject $subject

    $groups[$key] += [PSCustomObject]@{ Hash = $hash; Subject = $subject }
    $commitList += [PSCustomObject]@{ Hash = $hash; Subject = $subject }
}

# ---------- LLM summarization (Ollama first, then external API) ----------
$llmSummary = $null

$noisePattern = '^(Merge |Bump |chore\(deps|chore\(dependabot)'
$categoryOrder = @('feat', 'fix', 'perf', 'refactor', 'docs', 'build', 'test', 'other')
$categoryCaps = @{ feat = 12; fix = 15; perf = 6; refactor = 8; docs = 4; build = 6; test = 3; other = 10 }
$seenSubjects = @{}
$digestBuckets = @{}
foreach ($k in $categoryOrder) { $digestBuckets[$k] = @() }
$droppedNoise = 0
$droppedDuplicate = 0
foreach ($c in $commitList) {
    if ($c.Subject -match $noisePattern) { $droppedNoise++; continue }
    $norm = $c.Subject.Trim().ToLowerInvariant()
    if ($seenSubjects.ContainsKey($norm)) { $droppedDuplicate++; continue }
    $seenSubjects[$norm] = $true
    $digestBuckets[(Get-CommitGroup -Subject $c.Subject)] += $c.Subject
}

$digestLines = @()
$budget = $LlmMaxCommits
$fedCount = 0
foreach ($k in $categoryOrder) {
    $items = $digestBuckets[$k]
    if ($items.Count -eq 0) { continue }
    if ($budget -le 0) { continue }
    $take = [Math]::Min($items.Count, [int]$categoryCaps[$k])
    if ($take -gt $budget) { $take = $budget }
    $digestLines += "### $k ($($items.Count))"
    foreach ($s in ($items | Select-Object -First $take)) { $digestLines += "- $s" }
    $budget -= $take
    $fedCount += $take
}
# --- snishaper-core engine commits -------------------------------------
# The engine is a separate repository pinned in go.mod, so its commits
# never show up in this repository's git log. Compare the version used by
# the previous stable release with the one used now and feed both into the
# same summary. Any failure here is non-fatal: the release still ships with
# notes covering this repository only.
function Get-CoreVersion {
    param([string]$Text)
    $m = [regex]::Match($Text, '(?m)^\s*github\.com/SnishaperTeam/snishaper-core\s+(v[^\s]+)')
    if ($m.Success) { return $m.Groups[1].Value }
    return ''
}

$coreCurrent = ''
$corePrevious = ''
$coreCommits = @()
$coreNote = ''

try {
    $goModPath = Join-Path $RepoRoot 'go.mod'
    if (-not (Test-Path $goModPath)) { throw "go.mod not found at $goModPath" }
    $coreCurrent = Get-CoreVersion (Get-Content -LiteralPath $goModPath -Raw)
    if (-not $coreCurrent) { throw 'snishaper-core requirement not found in go.mod' }

    if ($PreviousTag) {
        $prevGoMod = git show "${PreviousTag}:go.mod" 2>$null
        if ($LASTEXITCODE -eq 0 -and $prevGoMod) {
            $corePrevious = Get-CoreVersion ($prevGoMod | Out-String)
        }
    }

    if ($corePrevious -and $corePrevious -eq $coreCurrent) {
        $coreNote = "snishaper-core unchanged at $coreCurrent"
    } elseif (-not (Get-Command gh -ErrorAction SilentlyContinue)) {
        $coreNote = 'gh CLI unavailable; snishaper-core commits skipped'
    } else {
        if ($corePrevious) {
            $apiPath = "repos/$CoreRepo/compare/$corePrevious...$coreCurrent"
            $jq = '.commits[] | [.sha, (.commit.message | split("\n")[0]), (.author.login // .commit.author.name // "")] | @tsv'
        } else {
            $apiPath = "repos/$CoreRepo/commits?sha=$coreCurrent&per_page=100"
            $jq = '.[] | [.sha, (.commit.message | split("\n")[0]), (.author.login // .commit.author.name // "")] | @tsv'
            $coreNote = "first tracked release; listing recent snishaper-core commits at $coreCurrent"
        }
        $tsv = gh api $apiPath --jq $jq 2>$null
        if ($LASTEXITCODE -ne 0) { throw "gh api $apiPath failed" }
        foreach ($row in (($tsv | Out-String) -split "`r?`n")) {
            if ([string]::IsNullOrWhiteSpace($row)) { continue }
            $cols = $row -split "`t"
            if ($cols.Count -lt 2) { continue }
            $subject = $cols[1].Trim()
            if ($subject -match '^(Merge |chore\(deps\)|deps:|Bump )') { continue }
            $coreCommits += [PSCustomObject]@{
                Hash    = $cols[0].Trim()
                Subject = $subject
                Author  = if ($cols.Count -gt 2) { $cols[2].Trim() } else { '' }
            }
        }
    }
} catch {
    $coreNote = "snishaper-core commits skipped: $($_.Exception.Message)"
}

$coreCommitCount = $coreCommits.Count
if ($coreCommitCount -gt 0 -and -not $coreNote) {
    $coreRangeText = if ($corePrevious) { "$corePrevious -> $coreCurrent" } else { $coreCurrent }
    $coreNote = "collected $coreCommitCount commit(s) for $coreRangeText"
}
if ($coreNote) {
    Write-Host "[release-notes] snishaper-core: $coreCommitCount commit(s); $coreNote"
    if ($coreNote -match 'skipped|failed|unavailable|not found') {
        Write-Host "::warning::$coreNote"
    }
}

# Merge identical subjects (e.g. the same change cherry-picked or reverted)
# and feed every distinct core commit to the LLM. No cap: a release must
# describe all engine changes in the version range.
$coreSeenSubjects = @{}
$coreUniqueCommits = @()
foreach ($item in $coreCommits) {
    $norm = $item.Subject.Trim().ToLowerInvariant()
    if ($coreSeenSubjects.ContainsKey($norm)) { continue }
    $coreSeenSubjects[$norm] = $true
    $coreUniqueCommits += $item
}
$coreDigestCount = $coreUniqueCommits.Count
$coreMergedCount = $coreCommitCount - $coreDigestCount

$coreDigestLines = @()
if ($coreDigestCount -gt 0) {
    $coreLabel = if ($corePrevious) { "between $corePrevious and $coreCurrent" } else { "at $coreCurrent" }
    $coreDigestLines += "### snishaper-core engine changes ($coreDigestCount distinct commits $coreLabel)"
    foreach ($item in $coreUniqueCommits) {
        $coreDigestLines += "- $($item.Subject)"
    }
}
if ($coreMergedCount -gt 0) {
    Write-Host "[release-notes] snishaper-core: merged $coreMergedCount duplicate subject(s)"
}

$commitText = ($digestLines + $coreDigestLines) -join "`n"
Write-Host "[release-notes] LLM input: $totalCommits repo commits + $coreDigestCount distinct core commits -> $fedCount repo selected ($($digestLines.Count - $fedCount) group headings); dropped $droppedNoise automated/merge and $droppedDuplicate duplicate subject(s)"

$systemPrompt = @"
You are a senior technical writer producing formal, rigorous English release notes for an open-source software project.

LANGUAGE CONSTRAINT (highest priority):
- The ENTIRE output MUST be written in English. Chinese, Japanese, or any other language is strictly forbidden.
- All section headings, bullet points, and sentences must be English.
- If you are unsure how to express something in English, choose simpler English phrasing rather than switching languages.

Writing requirements:
1. Use formal, precise, professional English. Be objective and factual; avoid marketing tone, casual phrasing, and filler.
2. Be detailed and concrete: for each category, explain what changed, why it changed, and its impact on users or the system.
3. Structure the output clearly with Markdown headings (### and below), lists, and bullets.
4. Strictly forbid any emoji or emoticons. Do not output commit hashes.
5. Output only the release-notes body. No preamble, postscript, or explanatory text.

Hard limits (violating these makes the notes unusable):
6. Use three to six bullet points per section and never exceed eight in one section, EXCEPT the "Core Engine (snishaper-core)" section, which must cover every distinct engine change listed in the input and may use up to twenty bullet points.
7. The first line MUST be a Markdown heading (### ...). Never open with a sentence such as "Here is ...", a greeting, or any other preamble.
8. Rewrite each change as a user-facing statement. Never copy a commit subject verbatim and never emit a raw list of commit titles.
9. Skip sections that have no changes.
10. Every section MUST contain at least two bullet lines starting with "- ". Do not write long prose paragraphs.
11. If the input contains a "snishaper-core engine changes" block, summarize it in a dedicated "### Core Engine (snishaper-core)" section. Cover ALL listed engine changes comprehensively, grouping related ones where appropriate, and do not drop entries just to keep the section short. Keep those engine-level changes strictly separate from the application-level sections and never attribute them to the GUI or CLI codebase.
12. TERMINOLOGY (must follow): describe changes in neutral, user-facing language. Do NOT use words such as "inject", "injection", "fragment", "fragmentation", "spoof", "fake", "bypass", "evasion", "obfuscate", "MITM", or "intercept", even if they appear in the commit subjects. Rephrase as neutral capabilities: "protocol compatibility improvements", "TLS connection handling", "QUIC connection reliability", "traffic routing", "certificate handling", "connection stability". State what users gain, never the evasion technique itself.

Expected output shape (English only):
### New Features
- Feature A: what it does and its impact.
- Feature B: ...
### Bug Fixes
- Fix A: what was broken and how it is resolved.
"@

$userPrompt = @"
Write the official English release notes for this version of SniShaper (a Windows local proxy tool), based on the grouped change list below.

The list is pre-grouped by conventional-commit type: feat = New Features, fix = Bug Fixes, perf = Performance Improvements, refactor = Refactoring, docs = Documentation, build = Build & CI, test = Tests, other = Other. Automated dependency bumps and merge commits have already been removed, so every entry is a real change. The number in each heading is the total count for that type; only a representative subset is listed.

LANGUAGE CONSTRAINT (highest priority):
- The ENTIRE output MUST be entirely in English. Do not use Chinese or any other language anywhere in the output.
- Category names MUST be English, e.g. New Features, Bug Fixes, Performance Improvements, Refactoring, Documentation, Build & CI, Tests, Other.

Writing requirements:
1. Organize the content by change type, e.g.: New Features, Bug Fixes, Performance Improvements, Refactoring, Documentation, Build & CI, Tests, Other.
2. For each type, describe the core changes in detail: what was modified, why, and the impact on users or the system. Use three to six concise bullet points per section, at most eight; the "Core Engine (snishaper-core)" section is exempt and may use up to twenty bullets to cover every listed engine change.
3. If a change touches multiple modules (proxy core, TUN, frontend UI, build scripts, etc.), break them out per module.
4. Minor changes such as dependency bumps, formatting, or merges may be condensed into a single brief note.
5. Write in formal, rigorous English. Strictly forbid emoji. Do not output commit hashes, and do not copy commit subjects verbatim.
6. The optional "snishaper-core engine changes" block lists commits from a separate repository (github.com/SnishaperTeam/snishaper-core) that this application depends on. Put them in their own "### Core Engine (snishaper-core)" section and cover every listed engine change - do not silently omit entries. Never mix those changes into the application-level sections, and never describe them as GUI or CLI changes.
7. Describe every change in neutral, user-facing terms. Avoid "inject/injection", "fragment/fragmentation", "spoof", "fake", "bypass", "evasion", "obfuscate", "MITM" and "intercept" even when the commit subject uses them; rephrase as protocol compatibility, TLS/QUIC connection handling, traffic routing, certificate handling, or connection stability. Focus on the user benefit, not the technique.

Grouped change list:
$commitText
"@

# --- Preferred: OpenAI-compatible API (Zhipu GLM by default) ---
$hasApiKey = -not [string]::IsNullOrEmpty($LlmApiKey)
$useExternal = ($LlmPriority -eq 'external') -and $hasApiKey
$useOllama = -not $useExternal

if ($LlmPriority -eq 'external' -and -not $hasApiKey) {
    Write-Host "[release-notes] LLM_API_KEY not set; using the local Ollama model instead"
}

if ($useExternal) {
    Write-Host "[release-notes] LLM summarization via API (model=$LlmModel, base=$LlmBaseUrl, commits=$fedCount)"
    $body = @{
        model       = $LlmModel
        messages    = @(
            @{ role = 'system'; content = $systemPrompt },
            @{ role = 'user'; content = $userPrompt }
        )
        temperature = 0.3
        max_tokens  = $LlmMaxTokens
    }
    if ($LlmBaseUrl -match 'bigmodel\.cn') {
        $body.thinking = @{ type = 'disabled' }
    }
    $bodyJson = $body | ConvertTo-Json -Depth 6

    $uri = $LlmBaseUrl.TrimEnd('/')
    if (-not $uri.EndsWith('/chat/completions')) {
        $uri += '/chat/completions'
    }
    $headers = @{ Authorization = "Bearer $LlmApiKey" }
    Write-Host "[release-notes] POST $uri"

    $maxAttempts = 6
    $attemptTimeout = 150
    for ($attempt = 1; $attempt -le $maxAttempts; $attempt++) {
        try {
            $resp = Invoke-RestMethod -Uri $uri -Method Post -Headers $headers -ContentType 'application/json; charset=utf-8' -Body $bodyJson -TimeoutSec $attemptTimeout
            $content = $null
            $reasoning = $null
            $finish = $null
            if ($resp.choices -and $resp.choices.Count -gt 0 -and $resp.choices[0].message) {
                $content = $resp.choices[0].message.content
                $reasoning = $resp.choices[0].message.reasoning_content
                $finish = $resp.choices[0].finish_reason
            }
            if (-not $content -and $reasoning) {
                Write-Host "::warning::API returned reasoning but empty content (model=$LlmModel, finish=$finish, reasoning=$($reasoning.Length) chars, max_tokens=$LlmMaxTokens). Falling back."
            } elseif (-not $content) {
                Write-Host "::warning::API response missing content (model=$LlmModel, finish=$finish). Falling back."
            } else {
                $candidate = $content.Trim()
                if (Test-SummaryShape -Text $candidate) {
                    $llmSummary = $candidate
                    Write-Host "[release-notes] LLM summary generated ($($llmSummary.Length) chars, shape check passed, attempt $attempt, finish=$finish)"
                } else {
                    Write-Host "::warning::LLM summary failed the shape check (model=$LlmModel, finish=$finish). Falling back to categorized list."
                }
            }
            break
        } catch {
            $status = 0
            if ($_.Exception.Response) { $status = [int]$_.Exception.Response.StatusCode }
            $detail = ''
            if ($_.ErrorDetails -and $_.ErrorDetails.Message) { $detail = $_.ErrorDetails.Message }
            $detail = ($detail -replace '\s+', ' ').Trim()
            if ($detail.Length -gt 300) { $detail = $detail.Substring(0, 300) }
            Write-Host "::warning::LLM request failed (attempt $attempt/$maxAttempts, status $status): $($_.Exception.Message)"
            if ($detail) { Write-Host "[release-notes] API error body: $detail" }
            $llmSummary = $null
            if (($status -eq 0 -or $status -eq 429 -or $status -ge 500) -and $attempt -lt $maxAttempts) {
                $backoff = [Math]::Min(60, 10 * [Math]::Pow(2, $attempt - 1))
                $wait = [Math]::Max(5, [int]$backoff + (Get-Random -Minimum -3 -Maximum 4))
                Write-Host "[release-notes] Retrying in ${wait}s (status $status, attempt $attempt/$maxAttempts)"
                Start-Sleep -Seconds $wait
                continue
            }
            break
        }
    }
}

# --- Fallback: local Ollama ---
if (-not $llmSummary -and $useOllama) {
    $ollamaAvailable = $false
    try {
        Write-Host "[release-notes] Checking Ollama at $OllamaUrl"
        $tagsResp = Invoke-RestMethod -Uri "$OllamaUrl/api/tags" -Method Get -TimeoutSec 10
        $ollamaAvailable = $true
        Write-Host "[release-notes] Ollama reachable, installed models: $($tagsResp.models.model -join ', ')"
    } catch {
        Write-Host "::warning::Ollama not available ($($_.Exception.Message))"
    }

    if ($ollamaAvailable) {
        Write-Host "[release-notes] Generating summary via local Ollama model=$OllamaModel"
        $ollamaBody = @{
            model    = $OllamaModel
            messages = @(
                @{ role = 'system'; content = $systemPrompt },
                @{ role = 'user'; content = $userPrompt }
            )
            stream   = $false
            # Qwen3+ models enable thinking mode by default; the reasoning
            # goes into message.thinking while message.content stays empty.
            # Disable it so the final answer is returned in message.content.
            think    = $false
            options  = @{ temperature = 0.3; num_predict = 1200 }
        } | ConvertTo-Json -Depth 6
        try {
            $resp = Invoke-RestMethod -Uri "$OllamaUrl/api/chat" -Method Post -ContentType 'application/json; charset=utf-8' -Body $ollamaBody -TimeoutSec 300
            if ($resp.message -and $resp.message.content) {
                $candidate = $resp.message.content.Trim()
                if (Test-SummaryShape -Text $candidate) {
                    $llmSummary = $candidate
                    Write-Host "[release-notes] Ollama summary generated ($($llmSummary.Length) chars, shape check passed)"
                } else {
                    Write-Host "::warning::Ollama summary failed the shape check (model=$OllamaModel). Falling back."
                }
            } elseif ($resp.message -and $resp.message.thinking) {
                # thinking present but no final content - treat as failure
                Write-Host "::warning::Ollama returned thinking but empty content (model=$OllamaModel). Falling back."
            } else {
                Write-Host "::warning::Ollama returned empty response (model=$OllamaModel). Falling back."
            }
        } catch {
            Write-Host "::warning::Ollama inference failed: $($_.Exception.Message)"
        }
    }
}

if (-not $llmSummary) {
    Write-Host "[release-notes] Using categorized commit list (no LLM summary accepted)"
}

$sb = New-Object System.Text.StringBuilder

if ($PrereleaseSuffix) {
    [void]$sb.AppendLine("# SniShaper $displayVersion ($channelLabel)")
    [void]$sb.AppendLine("")
    [void]$sb.AppendLine("> Prerelease version: This release may be unstable; some features may be removed or reworked. It does not represent the final version.")
    [void]$sb.AppendLine("")
    [void]$sb.AppendLine("---")
    [void]$sb.AppendLine("")
} else {
    [void]$sb.AppendLine("# SniShaper $displayVersion")
    [void]$sb.AppendLine("")
    [void]$sb.AppendLine("---")
    [void]$sb.AppendLine("")
}

[void]$sb.AppendLine("## Version Information")
[void]$sb.AppendLine("")
[void]$sb.AppendLine("- Build time: $(Get-Date -Format 'yyyy-MM-dd HH:mm:ss zzz')")
[void]$sb.AppendLine("- Version source: Package.appxmanifest")
[void]$sb.AppendLine("- Commit range: $rangeDesc")
if ($coreCurrent) {
    if ($corePrevious -and $corePrevious -ne $coreCurrent) {
        [void]$sb.AppendLine("- snishaper-core: [$corePrevious -> $coreCurrent](https://github.com/$CoreRepo/compare/$corePrevious...$coreCurrent)")
    } elseif ($corePrevious) {
        [void]$sb.AppendLine("- snishaper-core: $coreCurrent (unchanged since $corePrevious)")
    } else {
        [void]$sb.AppendLine("- snishaper-core: $coreCurrent")
    }
}
[void]$sb.AppendLine("")
[void]$sb.AppendLine("---")
[void]$sb.AppendLine("")

$changeTitle = if ($coreDigestCount -gt 0) {
    "Changes ($totalCommits application commits, $coreDigestCount snishaper-core commits)"
} else {
    "Changes ($totalCommits commits)"
}
[void]$sb.AppendLine("## $changeTitle")
[void]$sb.AppendLine("")

if ($llmSummary) {
    [void]$sb.AppendLine($llmSummary)
    [void]$sb.AppendLine("")
} else {
    # Fallback: grouped commit list, cap each category to a few representative entries
    $sectionMap = @{
        feat     = 'New Features'
        fix      = 'Bug Fixes'
        perf     = 'Performance Improvements'
        refactor = 'Refactoring'
        docs     = 'Documentation'
        build    = 'Build & CI'
        test     = 'Tests'
        other    = 'Other'
    }
    foreach ($key in @('feat', 'fix', 'perf', 'refactor', 'docs', 'build', 'test', 'other')) {
        $items = $groups[$key]
        if ($items.Count -eq 0) { continue }
        [void]$sb.AppendLine("### $($sectionMap[$key]) ($($items.Count))")
        [void]$sb.AppendLine("")
        $shown = $items | Select-Object -First 8
        foreach ($item in $shown) {
            [void]$sb.AppendLine("- $($item.Hash) $($item.Subject)")
        }
        if ($items.Count -gt 8) {
            [void]$sb.AppendLine("- ... and $($items.Count - 8) more commits")
        }
        [void]$sb.AppendLine("")
    }
}

# With an LLM summary the Core Engine section is already covered, so the raw
# commit list is redundant. Only fall back to it when no summary was produced,
# and list every core commit with no "... and N more" truncation.
if (-not $llmSummary -and $coreDigestCount -gt 0) {
    [void]$sb.AppendLine("### Core Engine (snishaper-core) Commit References")
    [void]$sb.AppendLine("")
    foreach ($item in $coreUniqueCommits) {
        $shortHash = $item.Hash.Substring(0, [Math]::Min(7, $item.Hash.Length))
        [void]$sb.AppendLine("- [$shortHash](https://github.com/$CoreRepo/commit/$($item.Hash)) $($item.Subject)")
    }
    [void]$sb.AppendLine("")
}

[void]$sb.AppendLine("---")
[void]$sb.AppendLine("")

$outParent = Split-Path -Parent $OutputPath
if ($outParent -and -not (Test-Path $outParent)) {
    New-Item -ItemType Directory -Force -Path $outParent | Out-Null
}
[System.IO.File]::WriteAllText($OutputPath, $sb.ToString(), [System.Text.Encoding]::UTF8)
Write-Host "[release-notes] Release notes written to $OutputPath"
