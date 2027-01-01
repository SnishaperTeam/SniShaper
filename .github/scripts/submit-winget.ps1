param(
    [Parameter(Mandatory = $true)]
    [string]$Tag,

    [string]$ReleaseRepo = 'SnishaperTeam/SniShaper',

    [string]$PackageId = 'SnishaperTeam.SniShaper',

    # Fork to push the submission branch to when no reusable PR is found.
    # Empty = derived from the token identity (bot -> SnishaperTeam/winget-pkgs,
    # user -> <login>/winget-pkgs).
    [string]$ForkRepo = '',

    # Public URL of the product privacy policy (repository policy 1.5.1).
    # Empty = WINGET_PRIVACY_URL env, then the canonical docs/PRIVACY.md URL.
    [string]$PrivacyUrl = '',

    [switch]$DryRun,

    # Refresh title/body of the existing open PR only (used after Dumplings creates it).
    [switch]$UpdatePrBodyOnly
)

# Submits (or refreshes) the winget-pkgs manifest PR for a stable SniShaper
# release. Runs API-only (no git clone):
#   1. Resolve release installers + SHA-256 digests from the release API.
#   2. Find an OPEN winget-pkgs PR we can push to (head repo is a fork this
#      token owns). If found, rename it and refresh its content; superseded
#      version directories are removed from the branch because winget-pkgs
#      validation accepts exactly one version directory per PR.
#   3. Otherwise create a branch on our fork and open a new PR.
#   4. Watch the Microsoft policy bot: when it asks for the CLA, reply
#      "@microsoft-github-policy-service agree" once; if it never asks, the
#      author has already signed and no reply is sent.
# Token candidates (first one that can both push to the fork and create PRs in
# microsoft/winget-pkgs wins): WINGET_APP_TOKEN (snishaper-policy-bot), then
# WINGET_USER_TOKEN (FORK_SYNC_TOKEN PAT).
# Requires PowerShell 7 (SkipHttpErrorCheck).

$ErrorActionPreference = 'Stop'
$Upstream = 'microsoft/winget-pkgs'
$Archs = @('x64', 'x86', 'arm64')
# Stable, version-independent URL to the published privacy policy. Policy
# 1.5.1 requires this exact URL in the defaultLocale manifest.
$CanonicalPrivacyUrl = 'https://github.com/SnishaperTeam/SniShaper/blob/main/docs/PRIVACY.md'
if (-not $PrivacyUrl) { $PrivacyUrl = $CanonicalPrivacyUrl }
# Stable Inno Setup AppIds, one per architecture (create-inno-installer.ps1).
$ProductCodes = @{
    'x64'   = '{3F2E4DA1-5C8B-4ECD-BDC4-426A5965F8D4}_is1'
    'x86'   = '{3F2E4DA1-5C8B-4ECD-BDC4-426A5965F8D5}_is1'
    'arm64' = '{3F2E4DA1-5C8B-4ECD-BDC4-426A5965F8D6}_is1'
}

function Invoke-GhApi {
    param(
        [Parameter(Mandatory = $true)][string]$Method,
        [Parameter(Mandatory = $true)][string]$Token,
        [Parameter(Mandatory = $true)][string]$Path,
        [object]$Body = $null
    )
    $headers = @{
        'Authorization'     = "Bearer $Token"
        'Accept'            = 'application/vnd.github+json'
        'X-GitHub-Api-Version' = '2022-11-28'
        'User-Agent'        = 'snishaper-winget-submit'
    }
    $json = $null
    if ($null -ne $Body) { $json = $Body | ConvertTo-Json -Depth 12 }
    for ($attempt = 0; $attempt -lt 3; $attempt++) {
        try {
            $response = Invoke-WebRequest -Uri "https://api.github.com$Path" `
                -Method $Method -Headers $headers -ContentType 'application/json' `
                -Body $json -SkipHttpErrorCheck
        }
        catch {
            if ($attempt -lt 2) { Start-Sleep -Seconds (2 * ($attempt + 1)); continue }
            throw
        }
        $status = [int]$response.StatusCode
        if ($status -in @(429, 500, 502, 503,504) -and $attempt -lt 2) {
            Start-Sleep -Seconds (2 * ($attempt + 1))
            continue
        }
        $content = $null
        if ($response.Content) { $content = $response.Content | ConvertFrom-Json }
        return [pscustomobject]@{ Status = $status; Data = $content }
    }
    throw "request failed after retries: $Method $Path"
}

function Get-TokenIdentity {
    param([string]$Token)
    $user = Invoke-GhApi -Method GET -Token $Token -Path '/user'
    if ($user.Status -ne 200) { return $null }
    return $user.Data
}

function Test-PrWrite {
    # Harmless probe: an empty PR create returns 422 (validation failed) when
    # the token may write pull requests, 403/404 when it may not. Nothing is
    # created either way.
    param([string]$Token)
    $probe = Invoke-GhApi -Method POST -Token $Token -Path "/repos/$Upstream/pulls" -Body @{}
    return ($probe.Status -eq 422)
}

function Get-ExpectedFork {
    param([object]$Actor)
    if ($Actor.type -eq 'Bot' -or $Actor.login -like '*[bot]') { return 'SnishaperTeam/winget-pkgs' }
    return "$($Actor.login)/winget-pkgs"
}

function Test-PolicyUrl {
    # Fail the submission early if the policy is not publicly reachable, so
    # CI never opens/refreshes a PR that will be rejected by policy 1.5.1.
    param([string]$Url)
    if (-not $Url -or $Url -notmatch '^https://') { return $false }
    try {
        $response = Invoke-WebRequest -Uri $Url -Method Head -MaximumRedirection 5 `
            -TimeoutSec 30 -SkipHttpErrorCheck
        return ([int]$response.StatusCode -ge 200 -and [int]$response.StatusCode -lt 400)
    }
    catch { return $false }
}

function Build-Manifests {
    param(
        [string]$Version,
        [string]$ReleaseDate,
        [hashtable]$Installers
    )
    $base = "manifests/$($PackageId.Substring(0,1).ToLower())/$($PackageId.Replace('.', '/'))/$Version"
    $repoUrl = "https://github.com/$ReleaseRepo"
    $notesUrl = "$repoUrl/releases/tag/$Tag"
    $manifests = [ordered]@{}

    $installerLines = @(
        '# yaml-language-server: $schema=https://aka.ms/winget-manifest.installer.1.12.0.schema.json',
        '',
        "PackageIdentifier: $PackageId",
        "PackageVersion: $Version",
        'InstallerType: inno',
        'Scope: machine',
        'ElevationRequirement: elevationRequired',
        "ReleaseDate: $ReleaseDate",
        'MinimumOSVersion: 10.0.18362.0',
        'InstallationMetadata:',
        '  DefaultInstallLocation: "%ProgramFiles%\\Snishaper"',
        '  Files:',
        '  - RelativeFilePath: snishaper.exe',
        '    FileType: launch',
        '    DisplayName: SniShaper',
        'Installers:'
    )
    foreach ($arch in $Archs) {
        $entry = $Installers[$arch]
        $installerLines += @(
            "- Architecture: $arch",
            "  InstallerUrl: $($entry.Url)",
            "  InstallerSha256: $($entry.Sha256)",
            "  ProductCode: `"$($ProductCodes[$arch])`"",
            '  AppsAndFeaturesEntries:',
            '  - DisplayName: Snishaper',
            "    DisplayVersion: $Version",
            '    Publisher: SnishaperTeam And JetCPPTeam',
            "    ProductCode: `"$($ProductCodes[$arch])`""
        )
    }
    $installerLines += @('ManifestType: installer', 'ManifestVersion: 1.12.0')
    $manifests["$base/$PackageId.installer.yaml"] = ($installerLines -join "`n") + "`n"

    $sharedLocale = @{
        Publisher      = 'SnishaperTeam'
        PublisherUrl   = 'https://github.com/SnishaperTeam'
        PackageName    = 'SniShaper'
        PackageUrl     = $repoUrl
        License        = 'GNU Affero General Public License v3.0'
        LicenseUrl     = "$repoUrl/blob/main/LICENSE"
        Copyright      = 'Copyright (c) SnishaperTeam contributors'
        CopyrightUrl   = "$repoUrl/blob/main/LICENSE"
        Moniker        = 'snishaper'
        Tags           = @('proxy', 'network', 'tls', 'ech', 'mitm')
        ReleaseNotesUrl = $notesUrl
    }
    $locales = @(
        @{
            Locale = 'en-US'; Type = 'defaultLocale'
            Short  = 'Windows local proxy tool with ECH injection, TLS fragmentation, QUIC connection rebuilding and lightweight server relay.'
            Long   = 'SniShaper is an open-source Windows desktop proxy tool with ECH injection, TLS-RF fragmentation, QUIC connection rebuilding and a lightweight server-mode relay. It integrates a system proxy, a TUN mode, per-site grouping rules, certificate management, an automatic updater and a Chinese, English and Russian user interface.'
        },
        @{
            Locale = 'zh-CN'; Type = 'locale'
            Short  = 'Windows 本地代理工具：ECH 注入、TLS 分片、QUIC 连接重建与轻量服务器模式中继。'
            Long   = 'SniShaper 是一款开源的 Windows 桌面代理工具，支持 ECH 注入、TLS-RF 分片、QUIC 连接重建和轻量服务器模式中继，内置系统代理、TUN 模式、站点分组规则、证书管理、自动更新以及中文、英文、俄语三种界面。'
        },
        @{
            Locale = 'ru-RU'; Type = 'locale'
            Short  = 'Локальный прокси-инструмент для Windows: внедрение ECH, фрагментация TLS, перестроение соединений QUIC и облегчённое серверное реле.'
            Long   = 'SniShaper — открытый настольный прокси-инструмент для Windows с поддержкой внедрения ECH, фрагментации TLS-RF, перестроения соединений QUIC и облегчённого серверного реле; встроены системный прокси, режим TUN, правила группировки сайтов, управление сертификатами, автообновление и интерфейс на китайском, английском и русском языках.'
        }
    )
    foreach ($loc in $locales) {
        $lines = @(
            "# yaml-language-server: `$schema=https://aka.ms/winget-manifest.$($loc.Type).1.12.0.schema.json",
            '',
            "PackageIdentifier: $PackageId",
            "PackageVersion: $Version",
            "PackageLocale: $($loc.Locale)",
            "Publisher: $($sharedLocale.Publisher)",
            "PublisherUrl: $($sharedLocale.PublisherUrl)",
            "PackageName: $($sharedLocale.PackageName)",
            "PackageUrl: $($sharedLocale.PackageUrl)",
            "License: $($sharedLocale.License)",
            "LicenseUrl: $($sharedLocale.LicenseUrl)",
            "Copyright: $($sharedLocale.Copyright)",
            "CopyrightUrl: $($sharedLocale.CopyrightUrl)",
            # Single-quoted YAML scalars: the localized texts contain ": "
            # (e.g. "для Windows: внедрение"), which is invalid inside a
            # plain scalar.
            "ShortDescription: '$($loc.Short.Replace("'", "''"))'",
            "Description: '$($loc.Long.Replace("'", "''"))'",
            "Moniker: $($sharedLocale.Moniker)"
        )
        # Policy 1.5.1: the defaultLocale manifest must carry PrivacyUrl.
        if ($loc.Type -eq 'defaultLocale') { $lines += "PrivacyUrl: $PrivacyUrl" }
        $lines += 'Tags:'
        foreach ($t in $sharedLocale.Tags) { $lines += "- $t" }
        $lines += @("ReleaseNotesUrl: $($sharedLocale.ReleaseNotesUrl)", "ManifestType: $($loc.Type)", 'ManifestVersion: 1.12.0')
        $manifests["$base/$PackageId.locale.$($loc.Locale).yaml"] = ($lines -join "`n") + "`n"
    }

    $manifests["$base/$PackageId.yaml"] = (@(
        '# yaml-language-server: $schema=https://aka.ms/winget-manifest.version.1.12.0.schema.json',
        '',
        "PackageIdentifier: $PackageId",
        "PackageVersion: $Version",
        'DefaultLocale: en-US',
        'ManifestType: version',
        'ManifestVersion: 1.12.0'
    ) -join "`n") + "`n"

    return $manifests
}

function Build-PrBody {
    param(
        [string]$Version,
        [hashtable]$Installers,
        [bool]$IsNewPackage
    )
    $repoUrl = "https://github.com/$ReleaseRepo"
    # Standard microsoft/winget-pkgs PR template. Keep it short and factual:
    # long marketing copy and installer tables are not part of the standard
    # template and slow review. Report installer digests in the Description.
    $kind = if ($IsNewPackage) { 'New package' } else { 'New version' }
    $digestList = foreach ($arch in $Archs) {
        $entry = $Installers[$arch]
        "- $arch ``$($entry.Sha256)``"
    }
    $bodyLines = [System.Collections.Generic.List[string]]::new()
    $bodyLines.Add('<!-- PR Title Format: "New package: Publisher.Name version X.Y.Z" or "New version: Publisher.Name version X.Y.Z" -->')
    $bodyLines.Add('')
    $bodyLines.Add('## Description')
    $bodyLines.Add('<!-- Describe what this PR changes. For manifest submissions, include the package name and version. -->')
    $bodyLines.Add('')
    $bodyLines.Add("$kind for ``$PackageId`` version ``$Version``.")
    $bodyLines.Add('')
    $bodyLines.Add('SniShaper is a free and open-source Windows desktop proxy tool published by')
    $bodyLines.Add('[SnishaperTeam](https://github.com/SnishaperTeam). The installers are official')
    $bodyLines.Add('release assets and their SHA-256 digests come from the GitHub release API:')
    $bodyLines.Add('')
    foreach ($line in $digestList) { $bodyLines.Add($line) }
    $bodyLines.Add('')
    $bodyLines.Add("Homepage: $repoUrl")
    $bodyLines.Add('')
    $bodyLines.Add('## Checklist')
    $bodyLines.Add('<!-- Place an "x" between the brackets to check an item. e.g: [x] -->')
    $bodyLines.Add('')
    $bodyLines.Add('- [x] I have read the [Windows Package Manager policies](https://github.com/microsoft/winget-pkgs/blob/master/doc/Policies.md).')
    $bodyLines.Add('- [x] The manifest identifiers and version match the release and the installer metadata.')
    $bodyLines.Add('- [x] Installer URLs are official publisher sources with stable SHA-256 digests.')
    $bodyLines.Add('- [x] The default locale manifest includes a publicly reachable PrivacyUrl.')
    return ($bodyLines -join "`n") + "`n"
}

function Remove-OtherVersions {
    # winget-pkgs validation accepts exactly one version directory per PR
    # ("more than one manifest" otherwise), so superseded versions of this
    # package that still live on the head branch are deleted. They were never
    # merged, so nothing published is lost.
    param(
        [string]$Token,
        [string]$HeadRepo,
        [string]$Branch,
        [string]$Version
    )
    $packageDir = "manifests/$($PackageId.Substring(0,1).ToLower())/$($PackageId.Replace('.', '/'))"
    $dirs = Invoke-GhApi -Method GET -Token $Token -Path "/repos/$HeadRepo/contents/$packageDir`?ref=$([uri]::EscapeDataString($Branch))"
    if ($dirs.Status -ne 200) { return }
    foreach ($dir in @($dirs.Data)) {
        if ($dir.type -ne 'dir' -or $dir.name -eq $Version) { continue }
        # Decide against microsoft/winget-pkgs, never against the fork/branch:
        # a version already published upstream is part of the PR base, not a
        # pre-merge leftover, and deleting it would revert a released version.
        $inUpstream = Invoke-GhApi -Method GET -Token $Token -Path "/repos/$Upstream/contents/$($dir.path)"
        if ($inUpstream.Status -eq 200) { continue }
        $files = Invoke-GhApi -Method GET -Token $Token -Path "/repos/$HeadRepo/contents/$($dir.path)?ref=$([uri]::EscapeDataString($Branch))"
        if ($files.Status -ne 200) {
            Write-Host "::error::cannot list $($dir.path) on $HeadRepo (HTTP $($files.Status))"
            exit 1
        }
        foreach ($file in @($files.Data)) {
            $del = Invoke-GhApi -Method DELETE -Token $Token -Path "/repos/$HeadRepo/contents/$($file.path)" `
                -Body @{ message = "Remove superseded $PackageId version $($dir.name) from this branch"; sha = $file.sha; branch = $Branch }
            if ($del.Status -ne 200) {
                Write-Host "::error::cannot delete $($file.path) (HTTP $($del.Status))"
                exit 1
            }
            Write-Host "[del] $($file.path)"
        }
    }
}

function Watch-Cla {
    param(
        [string]$Token,
        [int]$PrNumber,
        [string]$ActorLogin
    )
    # The policy bot posts the needsCLA comment only for authors who have not
    # signed yet; when the author has already signed, only the Azure badge
    # comment shows up and no reply must be sent.
    $deadline = (Get-Date).AddMinutes(15)
    $badgeSeenAt = $null
    $policyBot = 'microsoft-github-policy-service[bot]'
    while ((Get-Date) -lt $deadline) {
        $comments = Invoke-GhApi -Method GET -Token $Token -Path "/repos/$Upstream/issues/$PrNumber/comments?per_page=100"
        if ($comments.Status -eq 200) {
            $list = @($comments.Data)
            $needsCla = $list | Where-Object { $_.user.login -eq $policyBot -and $_.body -like '*Template: msftbot/needsCLA*' }
            $replied = $list | Where-Object { $_.user.login -eq $ActorLogin -and $_.body -match 'agree' }
            $badge = $list | Where-Object { $_.user.login -eq $policyBot -and $_.body -like '*Validation Pipeline Badge*' }
            if ($null -ne $needsCla -and @($needsCla).Count -gt 0) {
                if ($null -ne $replied -and @($replied).Count -gt 0) {
                    Write-Host '::notice::CLA already signed (agree reply present on the PR)'
                    return
                }
                $reply = Invoke-GhApi -Method POST -Token $Token -Path "/repos/$Upstream/issues/$PrNumber/comments" `
                    -Body @{ body = "@microsoft-github-policy-service agree" }
                if ($reply.Status -ne 201) {
                    Write-Host "::warning::agree reply failed (HTTP $($reply.Status)); sign the CLA manually on PR #$PrNumber"
                }
                else {
                    Write-Host '::notice::replied "@microsoft-github-policy-service agree" to the CLA request'
                }
                return
            }
            if ($null -ne $badge -and @($badge).Count -gt 0) {
                if ($null -eq $badgeSeenAt) { $badgeSeenAt = Get-Date }
                elseif (((Get-Date) - $badgeSeenAt).TotalMinutes -ge 3) {
                    # Badge is up and the CLA request never followed it: the
                    # author has already signed the CLA.
                    Write-Host '::notice::CLA signature was not requested (policy bot proceeded without it); skipping agree reply'
                    return
                }
            }
            if ($null -ne $replied -and @($replied).Count -gt 0 -and ($null -eq $needsCla -or @($needsCla).Count -eq 0)) {
                # An agree reply exists and no CLA request is pending.
                Write-Host '::notice::CLA already signed (agree reply present, no pending request)'
                return
            }
        }
        Start-Sleep -Seconds 30
    }
    Write-Host "::notice::CLA watch timed out; if the policy bot asks later, sign manually on PR #$PrNumber"
}

# --- token selection ---------------------------------------------------------

$token = $null
$actor = $null
$candidates = @(
    @{ Env = 'WINGET_APP_TOKEN'; Label = 'snishaper-policy-bot app token' },
    @{ Env = 'WINGET_USER_TOKEN'; Label = 'FORK_SYNC_TOKEN user PAT' }
)
foreach ($candidate in $candidates) {
    $value = [Environment]::GetEnvironmentVariable($candidate.Env)
    if (-not $value) { continue }
    $identity = Get-TokenIdentity -Token $value
    if ($null -eq $identity) {
        Write-Host "::warning::$($candidate.Label): /user failed, skipping"
        continue
    }
    if (-not (Test-PrWrite -Token $value)) {
        Write-Host "::warning::$($candidate.Label) ($($identity.login)) cannot create pull requests in $Upstream, skipping"
        continue
    }
    $token = $value
    $actor = $identity
    Write-Host "::notice::using $($candidate.Label) as $($actor.login)"
    break
}
if (-not $token) {
    Write-Host '::error::no usable token: set WINGET_APP_TOKEN (policy bot) or WINGET_USER_TOKEN (classic PAT with public_repo scope)'
    exit 1
}

if (-not $ForkRepo) { $ForkRepo = Get-ExpectedFork -Actor $actor }

# --- release facts -----------------------------------------------------------

$version = $Tag.TrimStart('v')
if (-not $version) {
    Write-Host "::error::cannot derive a package version from tag '$Tag'"
    exit 1
}
$release = Invoke-GhApi -Method GET -Token $token -Path "/repos/$ReleaseRepo/releases/tags/$([uri]::EscapeDataString($Tag))"
if ($release.Status -ne 200) {
    Write-Host "::error::release $Tag not found in $ReleaseRepo (HTTP $($release.Status))"
    exit 1
}
$releaseDate = ([datetime]$release.Data.published_at).ToString('yyyy-MM-dd')
$installers = @{}
foreach ($arch in $Archs) {
    $name = "Snishaper-$version-$($arch)Setup.exe"
    $asset = @($release.Data.assets) | Where-Object { $_.name -eq $name } | Select-Object -First 1
    if (-not $asset) {
        Write-Host "::error::release $Tag has no asset '$name'; cannot build the winget installer manifest"
        exit 1
    }
    if (-not $asset.digest -or $asset.digest -notlike 'sha256:*') {
        Write-Host "::error::asset '$name' has no sha256 digest"
        exit 1
    }
    $installers[$arch] = @{
        Url = $asset.browser_download_url
        Sha256 = $asset.digest.Substring(7).ToUpperInvariant()
    }
}

# --- upstream state ----------------------------------------------------------

$manifestBase = "manifests/$($PackageId.Substring(0,1).ToLower())/$($PackageId.Replace('.', '/'))"
$published = Invoke-GhApi -Method GET -Token $token -Path "/repos/$Upstream/contents/$manifestBase/$version"
if ($published.Status -eq 200) {
    Write-Host "::notice::$PackageId $version is already published in $Upstream; nothing to do"
    exit 0
}
$packageInMaster = Invoke-GhApi -Method GET -Token $token -Path "/repos/$Upstream/contents/$manifestBase"
$isNewPackage = ($packageInMaster.Status -ne 200)

# --- find a reusable PR (must be pushable by this identity) ------------------

$query = [uri]::EscapeDataString("repo:$Upstream is:pr is:open snishaper in:title")
$search = Invoke-GhApi -Method GET -Token $token -Path "/search/issues?q=$query&per_page=30"
$reusable = $null
$others = @()
if ($search.Status -eq 200) {
    foreach ($item in @($search.Data.items)) {
        $pr = Invoke-GhApi -Method GET -Token $token -Path "/repos/$Upstream/pulls/$($item.number)"
        if ($pr.Status -ne 200) { continue }
        $headFull = $pr.Data.head.repo.full_name
        if ($headFull -eq $ForkRepo) {
            $reusable = $pr.Data
        }
        else {
            $others += $pr.Data
        }
    }
}
foreach ($other in $others) {
    Write-Host "::notice::found open PR #$($other.number) from $($other.head.repo.full_name) but its head is not pushable with this identity; leaving it untouched"
}

$manifests = Build-Manifests -Version $version -ReleaseDate $releaseDate -Installers $installers
$prTitle = if ($isNewPackage) { "New package: $PackageId version $version" } else { "New version: $PackageId version $version" }
$prBody = Build-PrBody -Version $version -Installers $installers -IsNewPackage:$isNewPackage

# Preflight: a dead privacy policy URL would fail review under policy 1.5.1.
if (-not (Test-PolicyUrl -Url $PrivacyUrl)) {
    Write-Host "::error::privacy policy URL is not publicly reachable: $PrivacyUrl (set WINGET_PRIVACY_URL to override)"
    exit 1
}
Write-Host "::notice::privacy policy URL reachable: $PrivacyUrl"

if ($UpdatePrBodyOnly) {
    if (-not $reusable -or $reusable.head.repo.full_name -ne $ForkRepo) {
        Write-Host "::error::no open PR from $ForkRepo found to refresh"
        exit 1
    }
    $prNumber = $reusable.number
    if ($reusable.title -ne $prTitle -or $reusable.body -ne $prBody) {
        $patch = Invoke-GhApi -Method PATCH -Token $token -Path "/repos/$Upstream/pulls/$prNumber" `
            -Body @{ title = $prTitle; body = $prBody }
        if ($patch.Status -ne 200) {
            Write-Host "::error::cannot update PR #$prNumber title/body (HTTP $($patch.Status))"
            exit 1
        }
        Write-Host "::notice::PR #$prNumber title/body refreshed"
    }
    Write-Host "::notice::winget PR ready: https://github.com/$Upstream/pull/$prNumber"
    exit 0
}

if ($DryRun) {
    Write-Host "::group::plan"
    Write-Host "identity: $($actor.login) ($($actor.type))"
    Write-Host "fork:     $ForkRepo"
    Write-Host "version:  $version (release $Tag, published $releaseDate)"
    Write-Host "privacy:  $PrivacyUrl"
    Write-Host "title:    $prTitle"
    if ($reusable) { Write-Host "reuse:    PR #$($reusable.number) branch $($reusable.head.ref)" }
    else { Write-Host 'reuse:    none; a new branch and PR will be created' }
    Write-Host '::endgroup::'
    foreach ($path in $manifests.Keys) {
        Write-Host "::group::$path"
        Write-Host $manifests[$path]
        Write-Host '::endgroup::'
    }
    exit 0
}

# --- prepare the head branch -------------------------------------------------

if ($reusable) {
    $branch = $reusable.head.ref
    $headRepo = $reusable.head.repo.full_name
    Write-Host "::notice::reusing PR #$($reusable.number) (head $headRepo`:$branch)"
}
else {
    $headRepo = $ForkRepo
    $fork = Invoke-GhApi -Method GET -Token $token -Path "/repos/$headRepo"
    if ($fork.Status -ne 200) {
        if ($actor.type -eq 'Bot') {
            Write-Host "::error::fork $headRepo not found; create it once manually (bots cannot fork)"
            exit 1
        }
        $created = Invoke-GhApi -Method POST -Token $token -Path "/repos/$Upstream/forks" -Body @{}
        if ($created.Status -ne 202) {
            Write-Host "::error::cannot fork $Upstream (HTTP $($created.Status))"
            exit 1
        }
        $fork = Invoke-GhApi -Method GET -Token $token -Path "/repos/$headRepo"
        for ($i = 0; $i -lt 30 -and $fork.Status -ne 200; $i++) {
            Start-Sleep -Seconds 5
            $fork = Invoke-GhApi -Method GET -Token $token -Path "/repos/$headRepo"
        }
    }
    $sync = Invoke-GhApi -Method POST -Token $token -Path "/repos/$headRepo/merge-upstream" -Body @{ branch = 'master' }
    if ($sync.Status -eq 200) { Write-Host "::notice::fork synced: $($sync.Data.message)" }
    else { Write-Host "::warning::fork sync returned HTTP $($sync.Status); continuing with the current fork state" }

    $branch = "snishaperteam-snishaper-$version"
    $masterRef = Invoke-GhApi -Method GET -Token $token -Path "/repos/$headRepo/git/ref/heads/master"
    if ($masterRef.Status -ne 200) {
        Write-Host "::error::cannot resolve master on $headRepo (HTTP $($masterRef.Status))"
        exit 1
    }
    $masterSha = $masterRef.Data.object.sha
    $ref = Invoke-GhApi -Method GET -Token $token -Path "/repos/$headRepo/git/ref/heads/$([uri]::EscapeDataString($branch))"
    if ($ref.Status -eq 200) {
        Write-Host "::notice::branch $branch already exists on $headRepo"
    }
    else {
        $created = Invoke-GhApi -Method POST -Token $token -Path "/repos/$headRepo/git/refs" `
            -Body @{ ref = "refs/heads/$branch"; sha = $masterSha }
        if ($created.Status -ne 201) {
            Write-Host "::error::cannot create branch $branch on $headRepo (HTTP $($created.Status))"
            exit 1
        }
    }
}

# --- upload manifests (never delete existing files) --------------------------

foreach ($path in $manifests.Keys) {
    $content64 = [Convert]::ToBase64String([Text.Encoding]::UTF8.GetBytes($manifests[$path]))
    $encodedPath = [uri]::EscapeDataString($path).Replace('%2F', '/').Replace('%2E', '.')
    $existing = Invoke-GhApi -Method GET -Token $token -Path "/repos/$headRepo/contents/$encodedPath`?ref=$([uri]::EscapeDataString($branch))"
    $payload = @{
        message = "Add $PackageId version $version"
        content = $content64
        branch  = $branch
    }
    if ($existing.Status -eq 200) {
        $current = [Text.Encoding]::UTF8.GetString([Convert]::FromBase64String(($existing.Data.content -replace '\s', '')))
        if ($current -ceq $manifests[$path]) {
            Write-Host "[skip] $path already up to date"
            continue
        }
        $payload.sha = $existing.Data.sha
    }
    $put = Invoke-GhApi -Method PUT -Token $token -Path "/repos/$headRepo/contents/$encodedPath" -Body $payload
    if ($put.Status -ne 200 -and $put.Status -ne 201) {
        Write-Host "::error::failed to write $path (HTTP $($put.Status))"
        exit 1
    }
    Write-Host "[ok] $path"
}

Remove-OtherVersions -Token $token -HeadRepo $headRepo -Branch $branch -Version $version

# --- create or refresh the PR ------------------------------------------------

if ($reusable) {
    $prNumber = $reusable.number
    if ($reusable.title -ne $prTitle -or ($reusable.body -ne $prBody)) {
        $patch = Invoke-GhApi -Method PATCH -Token $token -Path "/repos/$Upstream/pulls/$prNumber" `
            -Body @{ title = $prTitle; body = $prBody }
        if ($patch.Status -ne 200) {
            Write-Host "::warning::cannot update PR #$prNumber title/body (HTTP $($patch.Status))"
        }
        else {
            Write-Host "::notice::PR #$prNumber title/body refreshed"
        }
    }
}
else {
    $head = "$($headRepo.Split('/')[0]):$branch"
    $existing = Invoke-GhApi -Method GET -Token $token -Path "/repos/$Upstream/pulls?head=$([uri]::EscapeDataString($head))&state=open"
    $prNumber = $null
    if ($existing.Status -eq 200) {
        $match = @($existing.Data) | Where-Object { $_.head.ref -eq $branch } | Select-Object -First 1
        if ($match) { $prNumber = $match.number }
    }
    if (-not $prNumber) {
        $created = Invoke-GhApi -Method POST -Token $token -Path "/repos/$Upstream/pulls" `
            -Body @{ title = $prTitle; head = $head; base = 'master'; body = $prBody }
        if ($created.Status -ne 201) {
            Write-Host "::error::cannot create the pull request (HTTP $($created.Status))"
            exit 1
        }
        $prNumber = $created.Data.number
        Write-Host "::notice::created PR #$prNumber - $($created.Data.html_url)"
    }
    else {
        Write-Host "::notice::open PR #$prNumber already exists for $head"
    }
}

Write-Host "::notice::winget submission ready: https://github.com/$Upstream/pull/$prNumber"
if ($env:GITHUB_STEP_SUMMARY) {
    Add-Content -Path $env:GITHUB_STEP_SUMMARY -Value "Winget: [PR #$prNumber](https://github.com/$Upstream/pull/$prNumber) ($prTitle)"
}

Watch-Cla -Token $token -PrNumber $prNumber -ActorLogin $actor.login
exit 0
