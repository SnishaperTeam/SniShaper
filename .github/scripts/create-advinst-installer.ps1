param(
    [Parameter(Mandatory = $true)][string]$RepoRoot,
    [Parameter(Mandatory = $true)][string]$Version,
    [Parameter(Mandatory = $false)][string]$Suffix = "",
    [Parameter(Mandatory = $false)][string[]]$Arch = @(),
    [Parameter(Mandatory = $false)][string]$AdvancedInstallerCli = ""
)

# Advanced Installer replacement for create-inno-installer.ps1. Same CI
# contract: one Snishaper-<version>[-<suffix>]-<arch>Setup.exe per built
# Windows GUI architecture, single multi-language EXE (en/zh/ru), classic
# wizard theme. Output lands in <RepoRoot>\installer\.

$ErrorActionPreference = 'Stop'

Set-Location $RepoRoot

$displayVersion = if ($Suffix) { "$Version-$Suffix" } else { "$Version" }
Write-Host "[advinst] Version=$Version Suffix=$Suffix Display=$displayVersion"

$publisher = 'SnishaperTeam And JetCPPTeam'

# --- locate AdvancedInstaller.com ---
$cli = $AdvancedInstallerCli
if (-not $cli) { $cli = $env:ADVINST_CLI }
if (-not $cli) {
    foreach ($caphyonRoot in @('C:\Program Files (x86)\Caphyon', 'D:\Program Files (x86)\Caphyon')) {
        $cand = Get-ChildItem -Path $caphyonRoot -Directory -Filter 'Advanced Installer*' -ErrorAction SilentlyContinue |
            ForEach-Object { Join-Path $_.FullName 'bin\x86\AdvancedInstaller.com' } |
            Where-Object { Test-Path $_ } |
            Select-Object -First 1
        if ($cand) { $cli = $cand; break }
    }
}
if (-not $cli -or -not (Test-Path $cli)) {
    Write-Host "::error::AdvancedInstaller.com not found (Advanced Installer install failed)"
    exit 1
}
Write-Host "[advinst] CLI: $cli"

$licenseFile = Join-Path $RepoRoot 'LICENSE'
if (-not (Test-Path $licenseFile)) {
    Write-Host "::error::LICENSE not found at repo root"
    exit 1
}
$iconPath = Join-Path $RepoRoot 'Assets\app.ico'
$logoPath = Join-Path $RepoRoot 'Assets\AppList.scale-400.png'
$themeRef = Join-Path $RepoRoot '.github\advinst\appinstaller-reference.aip'
foreach ($required in @($iconPath, $logoPath, $themeRef)) {
    if (-not (Test-Path $required)) {
        Write-Host "::error::required installer asset missing: $required"
        exit 1
    }
}

# --- work area (build\bin is gitignored) ---
$workRoot = Join-Path $RepoRoot 'build\bin\advinst'
if (Test-Path $workRoot) { Remove-Item $workRoot -Recurse -Force }
New-Item -ItemType Directory -Path $workRoot -Force | Out-Null

# LICENSE -> RTF for the setup EULA page.
$lic = Get-Content $licenseFile -Raw
$esc = $lic -replace '\\', '\\' -replace '\{', '\{' -replace '\}', '\}'
$esc = ($esc -replace "`r`n", '\par ') -replace "`n", '\par '
$rtf = "{\rtf1\ansi\deff0{\fonttbl{\f0\fswiss Segoe UI;}}\fs18$esc}"
$eulaRtf = Join-Path $workRoot 'license.rtf'
[System.IO.File]::WriteAllText($eulaRtf, $rtf)

$outDir = Join-Path $RepoRoot 'installer'
New-Item -ItemType Directory -Path $outDir -Force | Out-Null

# Distinct MSI UpgradeCode per architecture so parallel installs of
# different architectures do not upgrade each other away.
$upgradeCodes = @{
    'x64'   = '{3F2E4DA1-5C8B-4ECD-BDC4-426A5965F8D4}'
    'x86'   = '{3F2E4DA1-5C8B-4ECD-BDC4-426A5965F8D5}'
    'arm64' = '{3F2E4DA1-5C8B-4ECD-BDC4-426A5965F8D6}'
}

$requested = if ($Arch.Count -gt 0) { $Arch } else { @('x64', 'x86', 'arm64') }
$built = @()
foreach ($candidate in $requested) {
    $dir = Join-Path $RepoRoot "build/bin/gui/Windows/$candidate"
    if (Test-Path (Join-Path $dir 'snishaper.exe')) {
        $built += [pscustomobject]@{ Arch = $candidate; Dir = $dir }
    } else {
        Write-Host "::warning::no Windows GUI payload for '$candidate' (expected build/bin/gui/Windows/$candidate/snishaper.exe); skipping its installer"
    }
}
if ($built.Count -eq 0) {
    Write-Host "::error::no Windows GUI payload found (expected build/bin/gui/Windows/<arch>/snishaper.exe)"
    exit 1
}

$produced = @()

function Invoke-Advinst {
    param([string[]]$CliArgs)
    & $cli @CliArgs
    if ($LASTEXITCODE -ne 0) {
        throw "Advanced Installer failed: $($CliArgs -join ' ') (exit $LASTEXITCODE)"
    }
}

function Get-AdvinstComponentBlock {
    param([string]$Content, [string]$Cid)
    $m = [regex]::Match($Content, '(?s)  <COMPONENT cid="' + [regex]::Escape($Cid) + '">.*?</COMPONENT>\r?\n')
    if (-not $m.Success) {
        throw "component not found in reference project: $Cid"
    }
    return $m.Value
}

foreach ($entry in $built) {
    $arch = $entry.Arch
    $binDir = $entry.Dir
    $outName = "Snishaper-$displayVersion-$($arch)Setup"

    # Deterministic payload staging: the build output dir may contain
    # runtime junk (logs, caches) on developer machines; ship exactly the
    # same file set the Inno installer shipped.
    $stage = Join-Path $workRoot "$arch\payload"
    New-Item -ItemType Directory -Path "$stage\config", "$stage\rules" -Force | Out-Null
    Copy-Item (Join-Path $binDir 'snishaper.exe') $stage -Force
    foreach ($extra in @('SniShaperUpdater.exe', 'updater.json')) {
        $p = Join-Path $binDir $extra
        if (Test-Path $p) { Copy-Item $p $stage -Force }
    }
    if (Test-Path (Join-Path $binDir 'config\settings.json')) {
        Copy-Item (Join-Path $binDir 'config\settings.json') "$stage\config\" -Force
    } else {
        Copy-Item (Join-Path $RepoRoot 'config\settings.json') "$stage\config\" -Force
    }
    $ruleFiles = Get-ChildItem (Join-Path $binDir 'rules') -File -ErrorAction SilentlyContinue
    if (-not $ruleFiles) {
        $ruleFiles = Get-ChildItem (Join-Path $RepoRoot 'rules') -File
    }
    foreach ($f in $ruleFiles) { Copy-Item $f.FullName "$stage\rules\" -Force }

    $aip = Join-Path $workRoot "$arch\installer.aip"

    Write-Host "::group::Advanced Installer $arch"
    Invoke-Advinst @('/newproject', $aip, '-type', 'professional', '-lang', 'en', '-overwrite')
    Invoke-Advinst @('/edit', $aip, '/SetVersion', $Version)
    Invoke-Advinst @('/edit', $aip, '/SetProperty', 'ProductName=Snishaper')
    Invoke-Advinst @('/edit', $aip, '/SetProperty', "Manufacturer=$publisher")
    Invoke-Advinst @('/edit', $aip, '/SetProperty', "Publisher=$publisher")
    Invoke-Advinst @('/edit', $aip, '/SetOutputType', 'ExeInside', '-buildname', 'DefaultBuild')
    Invoke-Advinst @('/edit', $aip, '/SetPackageName', "$outName.exe", '-buildname', 'DefaultBuild')
    Invoke-Advinst @('/edit', $aip, '/SetOutputLocation', '-buildname', 'DefaultBuild', '-path', $outDir)
    if ($arch -eq 'arm64') {
        # /SetPackageType has no arm64 token (x86|x64|Intel64 only), but the
        # project schema accepts it; patch the build row directly.
        $aipText = [System.IO.File]::ReadAllText($aip)
        if ($aipText -match 'MsiPackageType="[^"]*"') {
            $aipText = $aipText -replace 'MsiPackageType="[^"]*"', 'MsiPackageType="arm64"'
        } else {
            $aipText = $aipText -replace '(BuildKey="DefaultBuild"[^>]*?)(UseLargeSchema=)', '$1MsiPackageType="arm64" $2'
        }
        [System.IO.File]::WriteAllText($aip, $aipText)
    } else {
        Invoke-Advinst @('/edit', $aip, '/SetPackageType', $arch, '-buildname', 'DefaultBuild')
    }
    Invoke-Advinst @('/edit', $aip, '/AddLanguage', '2052', '-buildname', 'DefaultBuild')
    Invoke-Advinst @('/edit', $aip, '/AddLanguage', '1049', '-buildname', 'DefaultBuild')
    Invoke-Advinst @('/edit', $aip, '/SetAppdir', '-buildname', 'DefaultBuild', '-path', '[ProgramFilesFolder]Snishaper')
    Invoke-Advinst @('/edit', $aip, '/SetIcon', '-icon', $iconPath)
    Invoke-Advinst @('/edit', $aip, '/SetOutputExeIcon', '-buildname', 'DefaultBuild', '-iconpath', $iconPath)
    Invoke-Advinst @('/edit', $aip, '/SetEula', '-rtf', $eulaRtf)
    Invoke-Advinst @('/edit', $aip, '/AddFile', 'APPDIR', "$stage\snishaper.exe", '-overwrite', 'always')
    foreach ($extra in @('SniShaperUpdater.exe', 'updater.json')) {
        $p = Join-Path $stage $extra
        if (Test-Path $p) {
            Invoke-Advinst @('/edit', $aip, '/AddFile', 'APPDIR', $p, '-overwrite', 'always')
        }
    }
    # User-managed files: seed only, never overwrite on update.
    Invoke-Advinst @('/edit', $aip, '/AddFile', 'APPDIR\config', "$stage\config\settings.json", '-overwrite', 'no')
    foreach ($f in $ruleFiles) {
        $overwrite = if ($f.Name -eq 'config.json') { 'no' } else { 'always' }
        Invoke-Advinst @('/edit', $aip, '/AddFile', 'APPDIR\rules', $f.FullName, '-overwrite', $overwrite)
    }
    Invoke-Advinst @('/edit', $aip, '/NewShortcut', '-name', 'Snishaper', '-dir', 'SHORTCUTDIR', '-target', 'APPDIR\snishaper.exe', '-wkdir', 'APPDIR', '-desc', 'Snishaper')
    Invoke-Advinst @('/edit', $aip, '/NewReg', '-RegKey', 'HKLM\Software\Snishaper', '-64bit')
    Invoke-Advinst @('/edit', $aip, '/NewReg', '-RegValue', 'HKLM\Software\Snishaper\Version', '-Data', $Version, '-64bit')
    Invoke-Advinst @('/edit', $aip, '/NewReg', '-RegValue', 'HKLM\Software\Snishaper\InstallPath', '-Data', '[APPDIR]', '-64bit')
    Invoke-Advinst @('/edit', $aip, '/NewReg', '-RegValue', 'HKLM\Software\Snishaper\Publisher', '-Data', $publisher, '-64bit')
    Invoke-Advinst @('/edit', $aip, '/SetFolderOperations', 'APPDIR', '-remove_folder', 'yes', '-remove_operation', 'Always', '-remove_on', 'Uninstall')
    Invoke-Advinst @('/edit', $aip, '/SetProperty', "UpgradeCode=$($upgradeCodes[$arch])")

    # Switch to the built-in "appinstaller" theme (modern single-page UI, no
    # banner bitmaps). No CLI command switches themes; the control/event rows
    # are copied from a GUI theme-switched reference project.
    $refText = [System.IO.File]::ReadAllText($themeRef)
    $ctrlBlock = Get-AdvinstComponentBlock $refText 'caphyon.advinst.msicomp.MsiControlComponent'
    $ctrlEventBlk = Get-AdvinstComponentBlock $refText 'caphyon.advinst.msicomp.MsiControlEventComponent'
    $nl = "`r`n"

    # FolderDlg wiring: the appinstaller theme's flyout ("custom install") went
    # straight to EndDialog, so users could not pick an install location.
    # Ground truth for the added/removed rows: AI COM automation output plus
    # the theme's own fragments (WelcomeDlg.aip, FolderDlg.aip).
    $ctrlEventBlk = [regex]::Replace($ctrlEventBlk, '(?m)^[ \t]*<ROW Dialog_="WelcomeDlg" Control_="Next"(?=[^>]*Condition="AI_INSTALL AND CustomInstallation)[^>]*Ordering="(?:2|8|9|10)"[^>]*/>\r?\n', '')
    $folderDlgEvents = @(
        '    <ROW Dialog_="WelcomeDlg" Control_="Next" Event="NewDialog" Argument="FolderDlg" Condition="AI_INSTALL AND CustomInstallation" Ordering="2"/>',
        '    <ROW Dialog_="FolderDlg" Control_="Next" Event="EndDialog" Argument="Return" Condition="AI_INSTALL AND CustomInstallation" Ordering="1"/>',
        '    <ROW Dialog_="FolderDlg" Control_="Back" Event="NewDialog" Argument="WelcomeDlg" Condition="AI_INSTALL AND CustomInstallation" Ordering="1"/>',
        '    <ROW Dialog_="FolderDlg" Control_="Next" Event="SpawnDialog" Argument="OutOfRbDiskDlg" Condition="AI_INSTALL AND CustomInstallation AND OutOfDiskSpace = 1 AND OutOfNoRbDiskSpace = 0 AND (PROMPTROLLBACKCOST=&quot;P&quot; OR NOT PROMPTROLLBACKCOST)" Ordering="2" Options="2"/>',
        '    <ROW Dialog_="FolderDlg" Control_="Next" Event="EnableRollback" Argument="False" Condition="AI_INSTALL AND CustomInstallation AND OutOfDiskSpace = 1 AND OutOfNoRbDiskSpace = 0 AND PROMPTROLLBACKCOST=&quot;D&quot;" Ordering="3" Options="2"/>',
        '    <ROW Dialog_="FolderDlg" Control_="Next" Event="SpawnDialog" Argument="OutOfDiskDlg" Condition="AI_INSTALL AND CustomInstallation AND ( (OutOfDiskSpace = 1 AND OutOfNoRbDiskSpace = 1) OR (OutOfDiskSpace = 1 AND PROMPTROLLBACKCOST=&quot;F&quot;) )" Ordering="4" Options="2"/>',
        '    <ROW Dialog_="FolderDlg" Control_="FolderDlgDialogInitializer" Event="[AI_ButtonText_Next_Orig]" Argument="[ButtonText_Next]" Condition="AI_INSTALL AND CustomInstallation" Ordering="0" Options="2"/>',
        '    <ROW Dialog_="FolderDlg" Control_="FolderDlgDialogInitializer" Event="[ButtonText_Next]" Argument="[[AI_CommitButton]]" Condition="AI_INSTALL AND CustomInstallation" Ordering="1" Options="2"/>',
        '    <ROW Dialog_="FolderDlg" Control_="FolderDlgDialogInitializer" Event="[AI_Text_Next_Orig]" Argument="[Text_Next]" Condition="AI_INSTALL AND CustomInstallation" Ordering="2" Options="2"/>',
        '    <ROW Dialog_="FolderDlg" Control_="FolderDlgDialogInitializer" Event="[Text_Next]" Argument="[Text_Install]" Condition="AI_INSTALL AND CustomInstallation" Ordering="3" Options="2"/>',
        '    <ROW Dialog_="FolderDlg" Control_="Back" Event="[ButtonText_Next]" Argument="[AI_ButtonText_Next_Orig]" Condition="AI_INSTALL AND CustomInstallation" Ordering="2" Options="2"/>',
        '    <ROW Dialog_="FolderDlg" Control_="Back" Event="[Text_Next]" Argument="[AI_Text_Next_Orig]" Condition="AI_INSTALL AND CustomInstallation" Ordering="3" Options="2"/>'
    ) -join $nl
    $ctrlEventBlk = $ctrlEventBlk.Replace('  </COMPONENT>' + $nl, $folderDlgEvents + $nl + '  </COMPONENT>' + $nl)
    $ctrlBlock = $ctrlBlock.Replace('  </COMPONENT>' + $nl,
        '    <ROW Dialog_="FolderDlg" Control="FolderDlgDialogInitializer" Type="DialogInitializer" X="0" Y="0" Width="0" Height="0" Attributes="0" Order="-1" TextLocId="-" HelpLocId="-" ExtDataLocId="-"/>' + $nl +
        '    <ROW Dialog_="WelcomeDlg" Control="CustomInstallBtn" Type="ImageButton" X="459" Y="210" Width="15" Height="28" Attributes="3" Text="[CustomInstallBtn]" TextStyle="[ImageBtnFont]" Order="400" MsiKey="WelcomeDlg#CustomInstallBtn" Options="1" ExtType="ImageButton"/>' + $nl +
        '  </COMPONENT>' + $nl)
    $c = [System.IO.File]::ReadAllText($aip)

    $fragRow = '    <ROW Fragment="MessageDlg.aip" Path="&lt;AI_THEMES&gt;appinstaller\fragments\MessageDlg.aip"/>' + "`r`n"
    foreach ($f in @('FolderDlg', 'LicenseAgreementDlg', 'MaintenanceTypeDlg', 'VerifyRemoveDlg', 'VerifyRepairDlg')) {
        $c = $c -replace ('(?m)^\s*<ROW Fragment="' + $f + '\.aip"[^/]*/>\r?\n'), ''
    }
    $c = $c -replace '&lt;AI_THEMES&gt;classic\\fragments\\', '&lt;AI_THEMES&gt;appinstaller\fragments\'
    $c = $c.Replace('    <ROW Fragment="MaintenanceWelcomeDlg.aip" Path="&lt;AI_THEMES&gt;appinstaller\fragments\MaintenanceWelcomeDlg.aip"/>' + "`r`n",
                    '    <ROW Fragment="MaintenanceWelcomeDlg.aip" Path="&lt;AI_THEMES&gt;appinstaller\fragments\MaintenanceWelcomeDlg.aip"/>' + "`r`n" + $fragRow)
    $c = [regex]::Replace($c, '(?s)  <COMPONENT cid="caphyon\.advinst\.msicomp\.MsiControlComponent">.*?</COMPONENT>\r?\n', $ctrlBlock)
    $c = [regex]::Replace($c, '(?s)  <COMPONENT cid="caphyon\.advinst\.msicomp\.MsiControlEventComponent">.*?</COMPONENT>\r?\n', $ctrlEventBlk)

    # Theme FolderDlg fragment: dialog visuals (folder path edit, browse).
    $c = $c.Replace('    <ROW Fragment="MessageDlg.aip" Path="&lt;AI_THEMES&gt;appinstaller\fragments\MessageDlg.aip"/>' + $nl,
                    '    <ROW Fragment="MessageDlg.aip" Path="&lt;AI_THEMES&gt;appinstaller\fragments\MessageDlg.aip"/>' + $nl +
                    '    <ROW Fragment="FolderDlg.aip" Path="&lt;AI_THEMES&gt;appinstaller\fragments\FolderDlg.aip"/>' + $nl)

    # EULA link on the About flyout: the appinstaller theme renders the
    # AiLicenseAgreementLink property as the AboutDlg hyperlink. Installer
    # logo: project-level rows mirroring a GUI theme-image customization.
    $c = $c.Replace('  <COMPONENT cid="caphyon.advinst.msicomp.MsiPropsComponent">' + $nl,
                    '  <COMPONENT cid="caphyon.advinst.msicomp.MsiPropsComponent">' + $nl +
                    '    <ROW Property="AiLicenseAgreementLink" Value="https://github.com/SnishaperTeam/SniShaper/blob/main/LICENSE"/>' + $nl +
                    '    <ROW Property="AppLogoIcon" Value="applogo.png" MultiBuildValue="DefaultBuild:AppList.scale400.png" Type="1" MsiKey="AppLogoIcon"/>' + $nl +
                    '    <ROW Property="AppLogoIconDark" Value="applogodark.png" MultiBuildValue="DefaultBuild:AppList.scale400.png" Type="1" MsiKey="AppLogoIconDark"/>' + $nl)
    $c = $c.Replace('  <COMPONENT cid="caphyon.advinst.msicomp.MsiBinaryComponent">' + $nl,
                    '  <COMPONENT cid="caphyon.advinst.msicomp.MsiBinaryComponent">' + $nl +
                    '    <ROW Name="AppList.scale400.png" SourcePath="' + $logoPath + '"/>' + $nl)
    foreach ($must in @('FolderDlgDialogInitializer', 'AiLicenseAgreementLink', 'AppList.scale400.png', 'appinstaller\fragments\FolderDlg.aip')) {
        if ($c -notmatch [regex]::Escape($must)) {
            throw "appinstaller theme patch incomplete: '$must' missing from $aip"
        }
    }
    if ($c -notmatch 'AI_ChooseTextStyles') {
        $c = $c.Replace('  <COMPONENT cid="caphyon.advinst.msicomp.MsiCustActComponent">' + "`r`n",
                        '  <COMPONENT cid="caphyon.advinst.msicomp.MsiCustActComponent">' + "`r`n" +
                        '    <ROW Action="AI_ChooseTextStyles" Type="1" Source="aicustact.dll" Target="ChooseTextStyles"/>' + "`r`n")
        $c = $c.Replace('    <ROW Action="AI_EnableDebugLog" Sequence="51"/>' + "`r`n",
                        '    <ROW Action="AI_EnableDebugLog" Sequence="51"/>' + "`r`n" +
                        '    <ROW Action="AI_ChooseTextStyles" Sequence="74"/>' + "`r`n")
    }
    $c = $c.Replace('<ATTRIBUTE name="UsedTheme" value="classic"/>', '<ATTRIBUTE name="UsedTheme" value="appinstaller"/>')
    if ($c -notmatch '"AiEmbeddedUI"') {
        $c = $c.Replace('    <ROW Property="AI_BITMAP_DISPLAY_MODE" Value="0"/>' + "`r`n",
                        '    <ROW Property="AiEmbeddedUI" MultiBuildValue="DefaultBuild:1"/>' + "`r`n" +
                        '    <ROW Property="AiWinUI" MultiBuildValue="DefaultBuild:1"/>' + "`r`n" +
                        '    <ROW Property="AI_BITMAP_DISPLAY_MODE" Value="0"/>' + "`r`n")
    }

    # LangOpt="1" folds all added languages into ONE multi-language setup
    # (UI language follows the OS locale); no CLI command exists for it.
    if ($c -notmatch 'LangOpt=') {
        $c = $c -replace '(BuildKey="DefaultBuild"[^>]*)/>', '$1 LangOpt="1"/>'
    }
    [System.IO.File]::WriteAllText($aip, $c)

    $setupExe = Join-Path $outDir "$outName.exe"
    if (Test-Path $setupExe) { Remove-Item $setupExe -Force }

    Invoke-Advinst @('/build', $aip)
    Write-Host "::endgroup::"

    if (-not (Test-Path $setupExe)) {
        Write-Host "::error::no setup exe produced for $arch (expected $setupExe)"
        exit 1
    }
    Write-Host "::notice::Advanced Installer setup ready: $setupExe ($([math]::Round((Get-Item $setupExe).Length / 1MB, 1)) MB)"
    $produced += $arch
}

Write-Host "::notice::installers produced: $($produced -join ', ')"
exit 0
