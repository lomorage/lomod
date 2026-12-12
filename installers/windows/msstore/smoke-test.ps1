<#
.SYNOPSIS
  Installs a (test-signed) Lomorage MSIX, launches it, uploads a synthetic photo through
  lomod's API, checks it was stored, then uninstalls. Screenshots and logs go to -EvidenceDir.

.DESCRIPTION
  For CI (windows-latest). Creates a throwaway account with a random password; the admin token
  it reads from the data dir is used, never printed. The photo is generated here: no real photos.
#>
param(
    [Parameter(Mandatory)][string]$Msix,
    [string]$IdentityName = "TODO-PartnerCenter-IdentityName",
    [string]$EvidenceDir = "evidence",
    [int]$Port = 8000
)

$ErrorActionPreference = "Stop"
New-Item -ItemType Directory -Force -Path $EvidenceDir | Out-Null
$EvidenceDir = (Resolve-Path $EvidenceDir).Path
$logFile = Join-Path $EvidenceDir "smoke.log"
$base = "http://127.0.0.1:$Port"
$script:failures = 0

function Log($m) { $l = "[{0}] {1}" -f (Get-Date -Format "HH:mm:ss"), $m; Write-Host $l; Add-Content -Path $logFile -Value $l }
function Ok($m) { Log "PASS  $m" }
function Bad($m) { Log "FAIL  $m"; $script:failures++ }
function Fatal($m) { Bad $m; throw $m }

Add-Type -AssemblyName System.Windows.Forms
Add-Type -AssemblyName System.Drawing
function Shot($name) {
    try {
        $b = [System.Windows.Forms.SystemInformation]::VirtualScreen
        $bmp = New-Object System.Drawing.Bitmap $b.Width, $b.Height
        $g = [System.Drawing.Graphics]::FromImage($bmp)
        $g.CopyFromScreen($b.Left, $b.Top, 0, 0, $bmp.Size)
        $p = Join-Path $EvidenceDir "$name.png"
        $bmp.Save($p, [System.Drawing.Imaging.ImageFormat]::Png)
        $g.Dispose(); $bmp.Dispose()
        Log "screenshot $name.png"
    } catch { Log "screenshot $name failed: $($_.Exception.Message)" }
}

function Wait-Status([int]$Seconds) {
    for ($i = 0; $i -lt $Seconds; $i++) {
        try {
            $r = Invoke-WebRequest -UseBasicParsing -Uri "$base/status" -TimeoutSec 2
            if ($r.StatusCode -eq 200) { return $true }
        } catch { }
        Start-Sleep -Seconds 1
    }
    return $false
}

function Collect-Logs($pkg, $dataDir) {
    $dst = Join-Path $EvidenceDir "logs"
    New-Item -ItemType Directory -Force -Path $dst | Out-Null
    $cands = @(
        (Join-Path $env:LOCALAPPDATA "Lomorage\Store"),
        (Join-Path $env:LOCALAPPDATA ("Packages\{0}\LocalCache\Local\Lomorage\Store" -f $pkg.PackageFamilyName))
    )
    foreach ($c in $cands) {
        if (Test-Path $c) {
            Log "launcher state dir: $c"
            Get-ChildItem $c -File -Filter *.log* | ForEach-Object { Copy-Item $_.FullName (Join-Path $dst ("launcher-" + $_.Name)) }
        }
    }
    $var = Join-Path $dataDir "var"
    if (Test-Path $var) {
        Get-ChildItem $var -Recurse -File -Filter *.log* | ForEach-Object { Copy-Item $_.FullName (Join-Path $dst ("lomod-" + $_.Name)) -ErrorAction SilentlyContinue }
    }
}

if (Wait-Status 1) { Fatal "port $Port already answers before install; the runner is not clean" }

# 1. Install
$installedAt = Get-Date
Add-AppxPackage -Path $Msix
$pkg = Get-AppxPackage -Name $IdentityName
if (-not $pkg) { Fatal "package $IdentityName not installed" }
Ok "installed $($pkg.PackageFullName) at $($pkg.InstallLocation)"
$appId = (Get-AppxPackageManifest $pkg).Package.Applications.Application.Id
$installFiles = @(Get-ChildItem -Recurse -File $pkg.InstallLocation).Count
Log "files in package: $installFiles"
if (Test-Path (Join-Path $pkg.InstallLocation "lomod\lomoupg.exe")) { Bad "lomoupg.exe is in the Store package" } else { Ok "no lomoupg.exe in the package" }
Shot "01-installed"

# 2. Launch through the app's AUMID, as the Start menu does
Start-Process "explorer.exe" "shell:AppsFolder\$($pkg.PackageFamilyName)!$appId"
if (-not (Wait-Status 120)) { Collect-Logs $pkg (Join-Path ([Environment]::GetFolderPath("MyPictures")) "Lomorage"); Shot "02-launch-failed"; Fatal "lomod /status did not answer within 120s" }
Ok "lomod answers /status after launching the packaged app"
foreach ($n in "lomorage", "lomod") {
    $p = @(Get-Process -Name $n -ErrorAction SilentlyContinue)
    if ($p.Count -ge 1) {
        $path = $p[0].Path
        Ok "$n.exe running ($path)"
        if ($path -and -not $path.StartsWith($pkg.InstallLocation, [StringComparison]::OrdinalIgnoreCase)) { Bad "$n.exe is not running from the package" }
    } else { Bad "$n.exe not running" }
}
$tasks = @(Get-ScheduledTask -ErrorAction SilentlyContinue | Where-Object { $_.TaskName -like "Lomorage*" })
if ($tasks.Count -eq 0) { Ok "no Lomorage scheduled task was created" } else { Bad "scheduled task(s) created: $($tasks.TaskName -join ', ')" }
Start-Sleep -Seconds 5
Shot "02-running"

# 3. Upload a synthetic photo through lomod's API
$dataDir = Join-Path ([Environment]::GetFolderPath("MyPictures")) "Lomorage"
$adminFile = Join-Path $dataDir "etc\admin.json"
for ($i = 0; $i -lt 30 -and -not (Test-Path $adminFile); $i++) { Start-Sleep 1 }
if (-not (Test-Path $adminFile)) { Fatal "no $adminFile - lomod did not use the expected data dir" }
Ok "lomod data dir is $dataDir"
$adminToken = (Get-Content $adminFile -Raw | ConvertFrom-Json).'admin-token'

$user = "msixsmoke"
$pass = [guid]::NewGuid().ToString("N")
$userBody = @{ Name = $user; Password = $pass } | ConvertTo-Json
Invoke-RestMethod -Method Post -Uri "$base/user" -Headers @{ Authorization = "token=$adminToken" } -ContentType "application/json" -Body $userBody | Out-Null
Ok "created throwaway user $user"
$basic = [Convert]::ToBase64String([Text.Encoding]::UTF8.GetBytes("${user}:${pass}:msix-smoke"))
$token = (Invoke-RestMethod -Uri "$base/login" -Headers @{ Authorization = "Basic $basic" }).Token
if (-not $token) { Fatal "login returned no token" }
Ok "logged in"

$photo = Join-Path $EvidenceDir "synthetic-photo.jpg"
$bmp = New-Object System.Drawing.Bitmap 640, 480
$g = [System.Drawing.Graphics]::FromImage($bmp)
$rect = New-Object System.Drawing.Rectangle 0, 0, 640, 480
$brush = New-Object System.Drawing.Drawing2D.LinearGradientBrush($rect, [System.Drawing.Color]::SteelBlue, [System.Drawing.Color]::Orange, 45.0)
$g.FillRectangle($brush, 0, 0, 640, 480)
$font = New-Object System.Drawing.Font "Arial", 20
$caption = "SYNTHETIC TEST IMAGE`nLomorage MSIX smoke test`n" + (Get-Date -Format o)
$g.DrawString($caption, $font, [System.Drawing.Brushes]::White, 20, 180)
$bmp.Save($photo, [System.Drawing.Imaging.ImageFormat]::Jpeg)
$g.Dispose(); $bmp.Dispose()
$sha1 = (Get-FileHash -Algorithm SHA1 $photo).Hash.ToLower()
Log "synthetic photo sha1 $sha1 ($((Get-Item $photo).Length) bytes)"

$auth = @{ Authorization = "token=$token" }
$up = Invoke-WebRequest -UseBasicParsing -Method Post -Uri "$base/asset/${sha1}?ext=jpg" -Headers $auth -InFile $photo -ContentType "application/octet-stream"
if ($up.StatusCode -eq 200) { Ok "upload accepted (HTTP 200)" } else { Fatal "upload returned HTTP $($up.StatusCode)" }
Set-Content -Path (Join-Path $EvidenceDir "upload-response.json") -Value $up.Content

$head = Invoke-WebRequest -UseBasicParsing -Method Head -Uri "$base/asset/$sha1" -Headers $auth
if ($head.StatusCode -eq 200) { Ok "HEAD /asset/<sha1> reports the asset as stored" } else { Bad "HEAD /asset/<sha1> returned $($head.StatusCode)" }

$dl = Join-Path $env:TEMP "msix-smoke-download.jpg"
Invoke-WebRequest -UseBasicParsing -Uri "$base/asset/${sha1}?byhash=1" -Headers $auth -OutFile $dl
if ((Get-FileHash -Algorithm SHA1 $dl).Hash.ToLower() -eq $sha1) { Ok "downloaded asset matches the upload byte for byte" } else { Bad "downloaded asset differs" }

$size = (Get-Item $photo).Length
$onDisk = @(Get-ChildItem $dataDir -Recurse -File -ErrorAction SilentlyContinue |
    Where-Object { $_.Length -eq $size -and $_.FullName -notlike "*\var\*" } |
    Where-Object { (Get-FileHash -Algorithm SHA1 $_.FullName).Hash.ToLower() -eq $sha1 })
if ($onDisk.Count -ge 1) { Ok "stored on disk: $($onDisk[0].FullName)" } else { Bad "uploaded photo not found under $dataDir" }

$newer = @(Get-ChildItem -Recurse -File $pkg.InstallLocation | Where-Object { $_.LastWriteTime -gt $installedAt })
$now = @(Get-ChildItem -Recurse -File $pkg.InstallLocation).Count
if ($newer.Count -eq 0 -and $now -eq $installFiles) { Ok "nothing written to the install directory" } else { Bad "install directory changed: $($newer.FullName -join ', ')" }
Shot "03-after-upload"

# 4. A second launch must not start a second launcher
Start-Process "explorer.exe" "shell:AppsFolder\$($pkg.PackageFamilyName)!$appId"
Start-Sleep -Seconds 8
$n = @(Get-Process -Name lomorage -ErrorAction SilentlyContinue).Count
if ($n -eq 1) { Ok "second launch kept a single launcher" } else { Bad "$n launcher processes after a second launch" }
Shot "04-second-launch"

# 5. Uninstall
Collect-Logs $pkg $dataDir
Get-Process -Name lomorage, lomod -ErrorAction SilentlyContinue | Stop-Process -Force -ErrorAction SilentlyContinue
Start-Sleep -Seconds 2
Remove-AppxPackage -Package $pkg.PackageFullName
if (Get-AppxPackage -Name $IdentityName) { Bad "package still installed after Remove-AppxPackage" } else { Ok "uninstalled" }
if (Wait-Status 3) { Bad "something still answers on port $Port after uninstall" } else { Ok "port $Port is free after uninstall" }
if ($onDisk.Count -ge 1 -and (Test-Path $onDisk[0].FullName)) { Ok "the user's photo library survives uninstall" } else { Bad "photo library gone after uninstall" }
Shot "05-uninstalled"

Log ""
if ($script:failures -gt 0) { throw "$($script:failures) smoke check(s) failed" }
Log "SMOKE PASS"
