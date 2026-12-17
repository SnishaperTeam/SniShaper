param(
    [string]$RepoRoot = (Get-Location).Path,
    [string]$Subject = 'CN=SnishaperTeam Code Signing, O=SnishaperTeam, C=CN',
    [int]$ValidYears = 10,
    [int]$KeyLength = 2048,
    [string]$Password = '',
    [string]$PublicPemPath = 'build/cert/code-signing-public.pem',
    [string]$PfxPath = 'build/cert/private/code-signing.pfx'
)

$ErrorActionPreference = 'Stop'

if (-not (Test-Path -LiteralPath $RepoRoot)) { throw "RepoRoot not found: $RepoRoot" }

$publicPem = Join-Path $RepoRoot $PublicPemPath
$pfx = Join-Path $RepoRoot $PfxPath
foreach ($p in @($publicPem, $pfx)) {
    $dir = Split-Path -Parent $p
    if ($dir -and -not (Test-Path -LiteralPath $dir)) {
        New-Item -ItemType Directory -Force -Path $dir | Out-Null
    }
}

if (-not $Password) {
    $bytes = New-Object byte[] 32
    [System.Security.Cryptography.RandomNumberGenerator]::Create().GetBytes($bytes)
    $Password = [Convert]::ToBase64String($bytes)
}

$cert = New-SelfSignedCertificate `
    -Type CodeSigningCert `
    -Subject $Subject `
    -KeyAlgorithm RSA `
    -KeyLength $KeyLength `
    -HashAlgorithm SHA256 `
    -KeyExportPolicy Exportable `
    -NotAfter (Get-Date).AddYears($ValidYears) `
    -CertStoreLocation 'Cert:\CurrentUser\My'

try {
    $secure = ConvertTo-SecureString -String $Password -Force -AsPlainText
    Export-PfxCertificate -Cert $cert -FilePath $pfx -Password $secure -Force | Out-Null

    $b64 = [Convert]::ToBase64String($cert.RawData, [Base64FormattingOptions]::InsertLineBreaks)
    $pem = "-----BEGIN CERTIFICATE-----`n$b64`n-----END CERTIFICATE-----`n"
    [IO.File]::WriteAllText($publicPem, $pem, [Text.UTF8Encoding]::new($false))

    $sha = [System.Security.Cryptography.SHA256]::Create().ComputeHash($cert.RawData)
    $fingerprint = ([BitConverter]::ToString($sha)).Replace('-', '').ToLowerInvariant()

    $privateDir = Split-Path -Parent $pfx
    $pfxBase64Path = Join-Path $privateDir 'pfx-base64.txt'
    $passwordPath = Join-Path $privateDir 'password.txt'
    [IO.File]::WriteAllText($pfxBase64Path, [Convert]::ToBase64String([IO.File]::ReadAllBytes($pfx)), [Text.ASCIIEncoding]::new())
    [IO.File]::WriteAllText($passwordPath, $Password, [Text.ASCIIEncoding]::new())

    Write-Output "SUBJECT=$($cert.Subject)"
    Write-Output "SERIAL=$($cert.SerialNumber)"
    Write-Output "VALID_TO=$($cert.NotAfter.ToString('o'))"
    Write-Output "SHA256=$fingerprint"
    Write-Output "PFX=$pfx"
    Write-Output "PFX_BASE64_FILE=$pfxBase64Path"
    Write-Output "PASSWORD_FILE=$passwordPath"
    Write-Output "PUBLIC_PEM=$publicPem"
} finally {
    $thumb = $cert.Thumbprint
    Remove-Item -Path "Cert:\CurrentUser\My\$thumb" -Force -ErrorAction SilentlyContinue
    $cert.Dispose()
}
