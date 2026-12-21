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
  $Context.CurrentState.Installer += [ordered]@{
    Architecture           = $Arch
    InstallerType          = 'inno'
    InstallerUrl           = $Asset[0].browser_download_url | ConvertTo-UnescapedUri
    AppsAndFeaturesEntries = @(
      [ordered]@{
        DisplayVersion = $Context.CurrentState.Version
      }
    )
  }
}

$Update = Get-DumplingsTaskUpdate -Context $Context -CurrentState $Context.CurrentState
if ($Update.NeedsMetadata) {
  try {
    # ReleaseTime
    $Update.CandidateState.ReleaseTime = $Release.published_at.ToUniversalTime()

    # Release notes from the GitHub release body via Ice.
    $null = Register-DumplingsTaskIce -Context $Context -GitHubRelease $Release -CurrentState $Update.CandidateState

    # ReleaseNotesUrl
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
