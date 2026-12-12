<#
.SYNOPSIS
  Builds the UNSIGNED Microsoft Store MSIX for Lomorage (lomod + the Store launcher).

.DESCRIPTION
  Store edition = the windows-cli release zip's lomod, ffmpeg/exiftool and libvips DLLs, under
  lomod\ in the package, plus lomorage.exe (installers/windows/msstore/launcher) as the entry
  point, minus everything for self-update and the PowerShell install: lomoupg.exe, the update/
  tray/start/stop scripts, lomod.args. No scheduled task is created anywhere: autostart is the
  manifest's windows.startupTask.

  The package is NOT signed: the Microsoft Store re-signs MSIX submissions. Never add a real
  certificate here. makeappx validates AppxManifest.xml against the Windows SDK schemas.

.EXAMPLE
  .\build-msix.ps1 -PayloadZip lomorage-windows-amd64-<ver>.zip -LauncherExe lomorage.exe -Version 2026.1207.1222.0
#>
param(
    [Parameter(Mandatory)][string]$PayloadZip,
    [Parameter(Mandatory)][string]$LauncherExe,
    [Parameter(Mandatory)][string]$Version,
    [string]$OutDir = "out",
    # TODO(Partner Center): pass the real Product identity values once the app name is reserved.
    [string]$IdentityName,
    [string]$Publisher,
    [string]$PublisherDisplayName
)

$ErrorActionPreference = "Stop"
if ($Version -notmatch '^\d{1,5}\.\d{1,5}\.\d{1,5}\.0$') {
    throw "Version '$Version' must be four-part with a trailing .0 (the Store reserves the last part)"
}

$here = $PSScriptRoot
New-Item -ItemType Directory -Force -Path $OutDir | Out-Null
$OutDir = (Resolve-Path $OutDir).Path
$stage = Join-Path $OutDir "stage"
if (Test-Path $stage) { Remove-Item -Recurse -Force $stage }
New-Item -ItemType Directory -Path $stage | Out-Null

$lomodDir = Join-Path $stage "lomod"
Expand-Archive -Path $PayloadZip -DestinationPath $lomodDir
if (-not (Test-Path (Join-Path $lomodDir "lomod.exe"))) { throw "lomod.exe not found at the top of $PayloadZip" }

# Store edition: no self-update, no scheduled task, no PowerShell installer or tray.
$drop = @(
    "lomoupg.exe", "lomorage-update.ps1", "lomorage-tray.ps1", "lomorage-post-update.bat",
    "lomorage-start.bat", "lomorage-stop.bat", "lomorage-start-hidden.vbs", "install.ps1",
    "lomod.args", "version.txt"
)
foreach ($name in $drop) {
    $p = Join-Path $lomodDir $name
    if (Test-Path $p) { Remove-Item -Force $p; Write-Host "dropped $name" }
}
$left = @(Get-ChildItem -Recurse -File $stage | Where-Object { $_.Name -match 'lomoupg|\.ps1$|\.bat$|\.vbs$' })
if ($left.Count -gt 0) { throw "Store payload still has update/installer files: $($left.FullName -join ', ')" }

Copy-Item $LauncherExe (Join-Path $stage "lomorage.exe")
Copy-Item -Recurse (Join-Path $here "Assets") (Join-Path $stage "Assets")

$text = (Get-Content (Join-Path $here "AppxManifest.xml.in") -Raw).Replace("{{VERSION}}", $Version)
[xml]$manifest = $text
if ($IdentityName) { $manifest.Package.Identity.Name = $IdentityName }
if ($Publisher) { $manifest.Package.Identity.Publisher = $Publisher }
if ($PublisherDisplayName) { $manifest.Package.Properties.PublisherDisplayName = $PublisherDisplayName }
$manifest.Save((Join-Path $stage "AppxManifest.xml"))

$kit = Get-ChildItem "${env:ProgramFiles(x86)}\Windows Kits\10\bin\*\x64\makeappx.exe" |
    Sort-Object { [version]$_.Directory.Parent.Name } | Select-Object -Last 1
if (-not $kit) { throw "makeappx.exe not found (Windows SDK)" }

$msix = Join-Path $OutDir ("Lomorage_{0}_x64.msix" -f $Version)
& $kit.FullName pack /d $stage /p $msix /o
if ($LASTEXITCODE -ne 0) { throw "makeappx pack failed ($LASTEXITCODE)" }
Write-Host "built (unsigned): $msix"
$msix
