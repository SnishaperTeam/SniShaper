param($Context)

$Release = Invoke-DumplingsTaskSource

# Version: stable tags are v<version> (e.g. v1.30.3.3).
$Context.CurrentState.Version = $Release.tag_name -replace '^v'

# Select the three full Inno Setup installers published by the release
# pipeline. Exclude portable ZIPs, checksum sidecars, and updater EXEs.
$Archs = @('x64', 'x86', 'arm64')
foreach ($Arch in $Archs) {
  $Pattern = "Snishaper-$($Context.CurrentState.Version)-$($Arch)Setup.exe"
  $Asset = @($Release.assets | Where-Object { $_.name -ceq $Pattern })
  if ($Asset.Count -ne 1) {
    throw "Expected exactly one installer asset named '$Pattern', found $($Asset.Count)."
  }
  # Only the URL changes between releases. ProductCode, publisher and ARP
  # entries are parser-owned (static analysis of the installer) or inherited
  # from the published manifest; do not override them here.
  $Context.CurrentState.Installer += [ordered]@{
    Architecture  = $Arch
    InstallerType = 'inno'
    InstallerUrl  = $Asset[0].browser_download_url | ConvertTo-UnescapedUri
  }
}

$Update = Get-DumplingsTaskUpdate -Context $Context -CurrentState $Context.CurrentState
if ($Update.NeedsMetadata) {
  try {
    # ReleaseTime
    $Update.CandidateState.ReleaseTime = $Release.published_at.ToUniversalTime()

    # Link to the GitHub release for change details. ReleaseNotes is omitted
    # on purpose: the release body is mostly generated asset/checksum tables,
    # which winget policy rejects as release notes. ReleaseNotesUrl is valid.
    $Update.CandidateState.Locale += [ordered]@{
      Locale = 'en-US'
      Key    = 'ReleaseNotesUrl'
      Value  = $Release.html_url
    }
  } catch {
    Write-DumplingsTaskWarning -Context $Context -ErrorRecord $_
  }
}
Complete-DumplingsTaskUpdate -Context $Context -Update $Update
