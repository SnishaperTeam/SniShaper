param(
    [Parameter(Mandatory = $true)][string]$PfxPath,
    [Parameter(Mandatory = $true)][string]$PfxPassword,
    [Parameter(Mandatory = $true)][string[]]$Targets,
    [string]$TimestampUrl = 'http://timestamp.digicert.com'
)

$ErrorActionPreference = 'Stop'

if (-not (Test-Path -LiteralPath $PfxPath)) {
    Write-Host "::error::code signing certificate not found: $PfxPath"
    exit 1
}

$cert = New-Object System.Security.Cryptography.X509Certificates.X509Certificate2($PfxPath, $PfxPassword)
$thumb = $cert.Thumbprint
Write-Host "::notice::code signing cert: $($cert.Subject) (SHA1 thumbprint $thumb)"

$signtool = $null
$searchRoots = @()
if ($env:WindowsSdkDir) { $searchRoots += (Join-Path $env:WindowsSdkDir 'bin') }
foreach ($drive in (Get-PSDrive -PSProvider FileSystem).Root) {
    $searchRoots += (Join-Path $drive 'Windows Kits\10\bin')
    $searchRoots += (Join-Path $drive 'Program Files (x86)\Windows Kits\10\bin')
    $searchRoots += (Join-Path $drive 'Program Files\Windows Kits\10\bin')
}
$inPath = Get-Command signtool -ErrorAction SilentlyContinue
if ($inPath) { $signtool = $inPath.Source }
foreach ($root in $searchRoots) {
    if ($signtool -or -not (Test-Path -LiteralPath $root)) { continue }
    $candidates = Get-ChildItem -LiteralPath $root -Filter 'signtool.exe' -Recurse -ErrorAction SilentlyContinue |
        Where-Object { $_.FullName -match '\\x64\\signtool\.exe$' }
    if ($candidates) {
        $signtool = ($candidates | Sort-Object FullName | Select-Object -Last 1).FullName
    }
}
if (-not $signtool) {
    Write-Host '::error::signtool.exe not found (Windows SDK missing)'
    exit 1
}
Write-Host "::notice::signtool: $signtool"

$signed = 0
$skipped = 0
foreach ($target in $Targets) {
    if (-not (Test-Path -LiteralPath $target)) {
        Write-Host "::warning::sign target not found, skipping: $target"
        $skipped++
        continue
    }
    $common = @('sign', '/fd', 'sha256', '/f', $PfxPath, '/p', $PfxPassword)
    $signArgs = $common + @('/tr', $TimestampUrl, '/td', 'sha256') + @($target)
    # Timestamp server can be unreachable in CI; retry without it so a
    # network hiccup never blocks a release. Signature remains valid, only
    # the "signed after cert expiry" proof is lost.
    & $signtool @signArgs 2>&1 | ForEach-Object { Write-Host $_ }
    if ($LASTEXITCODE -ne 0) {
        Write-Host '::warning::timestamped signing failed, retrying without timestamp'
        $signArgs = $common + @($target)
        & $signtool @signArgs 2>&1 | ForEach-Object { Write-Host $_ }
        if ($LASTEXITCODE -ne 0) {
            Write-Host "::error::signtool failed for $target"
            exit 1
        }
    }
    $sig = Get-AuthenticodeSignature -LiteralPath $target
    if ($sig.Status -eq 'NotSigned' -or -not $sig.SignerCertificate -or
        $sig.SignerCertificate.Thumbprint -ne $thumb) {
        Write-Host "::error::signature verification failed for $target (status=$($sig.Status))"
        exit 1
    }
    Write-Host "::notice::signed + verified: $target"
    $signed++
}

if ($signed -eq 0 -and $Targets.Count -gt 0) {
    Write-Host '::error::no executable was signed'
    exit 1
}
Write-Host "::notice::signed $signed executable(s), skipped $skipped"
