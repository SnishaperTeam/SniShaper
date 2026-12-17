param(
    [Parameter(Mandatory = $true)][string]$CertPath,
    [Parameter(Mandatory = $true)][string]$NotesPath,
    [string]$TimestampUrl = 'http://timestamp.digicert.com'
)

$ErrorActionPreference = 'Stop'

if (-not (Test-Path -LiteralPath $CertPath)) {
    Write-Host "::error::code signing public certificate not found: $CertPath"
    exit 1
}
if (-not (Test-Path -LiteralPath $NotesPath)) {
    Write-Host "::error::release notes file not found: $NotesPath"
    exit 1
}

$pem = [IO.File]::ReadAllText($CertPath)
if ($pem -notmatch '(?s)-----BEGIN CERTIFICATE-----\s*(.*?)\s*-----END CERTIFICATE-----') {
    Write-Host "::error::certificate is not in PEM format: $CertPath"
    exit 1
}
$der = [Convert]::FromBase64String(($Matches[1] -replace '\s', ''))
$cert = New-Object System.Security.Cryptography.X509Certificates.X509Certificate2 -ArgumentList (, $der)
$sha = [System.Security.Cryptography.SHA256]::Create().ComputeHash($der)
$fingerprint = ([BitConverter]::ToString($sha)).Replace('-', '').ToLowerInvariant()

$validTo = $cert.NotAfter.ToUniversalTime().ToString('yyyy-MM-dd')
$pemTrim = $pem.Trim()

$sb = New-Object System.Text.StringBuilder
[void]$sb.AppendLine('## Binary Signatures')
[void]$sb.AppendLine('')
[void]$sb.AppendLine('All distributed Windows executables (GUI, CLI, Inno Setup installer, and the portable updater) are Authenticode-signed with a single long-lived code-signing certificate. The same keypair is reused across releases, so the public key below stays valid for verifying every signed binary we ship.')
[void]$sb.AppendLine('')
[void]$sb.AppendLine("- **Subject:** $($cert.Subject)")
[void]$sb.AppendLine("- **Valid to:** $validTo")
[void]$sb.AppendLine("- **SHA-256 fingerprint:** ``$fingerprint``")
[void]$sb.AppendLine("- **Timestamp authority:** $TimestampUrl (RFC 3161, applied when reachable)")
[void]$sb.AppendLine('')
[void]$sb.AppendLine('Verify a downloaded executable on Windows with:')
[void]$sb.AppendLine('')
[void]$sb.AppendLine('```powershell')
[void]$sb.AppendLine('Get-AuthenticodeSignature .\snishaper.exe | Select-Object Status, SignerCertificate')
[void]$sb.AppendLine('```')
[void]$sb.AppendLine('')
[void]$sb.AppendLine('Because the certificate is self-signed, Windows reports the publisher as unknown until the public certificate is trusted. Import it into the **Trusted Root Certification Authorities** store (or **Trusted Publishers**) to clear the warning:')
[void]$sb.AppendLine('')
[void]$sb.AppendLine('```powershell')
[void]$sb.AppendLine('certutil -addstore -f Root .\code-signing-public.pem')
[void]$sb.AppendLine('```')
[void]$sb.AppendLine('')
[void]$sb.AppendLine('Public certificate (PEM):')
[void]$sb.AppendLine('')
[void]$sb.AppendLine('```text')
[void]$sb.AppendLine($pemTrim)
[void]$sb.AppendLine('```')

$existing = [IO.File]::ReadAllText($NotesPath, [Text.Encoding]::UTF8)
[IO.File]::WriteAllText($NotesPath, $existing.TrimEnd() + "`n`n---`n`n" + $sb.ToString() + "`n", [Text.UTF8Encoding]::new($false))
Write-Host "::notice::appended Binary Signatures section (SHA-256 $fingerprint) to $NotesPath"
