<#
.SYNOPSIS
  Installs a (test-signed) Lomorage MSIX, launches it, uploads a synthetic photo through
  lomod's API, checks it was stored, then uninstalls. Screenshots and logs go to -EvidenceDir.

.DESCRIPTION
  For CI (windows-latest). Creates a throwaway account with a random password; the admin token
  it reads from the data dir is used, never printed. The photo is testdata/synthetic-photo.jpg,
  a generated image (no real photo) with EXIF DateTimeOriginal/CreateDate/ModifyDate, because
  lomod rejects an image with no capture time ("No create time").
  Screenshots are evidence only: a missing one is a warning, never a failure.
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
function Warn($m) { Log "WARN  $m" }
function Fatal($m) { Bad $m; throw $m }

Add-Type -AssemblyName System.Windows.Forms
Add-Type -AssemblyName System.Drawing
Add-Type -Namespace Smoke -Name Win32 -MemberDefinition @"
[StructLayout(LayoutKind.Sequential)] public struct RECT { public int Left; public int Top; public int Right; public int Bottom; }
[DllImport("user32.dll")] public static extern bool SetForegroundWindow(IntPtr hWnd);
[DllImport("user32.dll")] public static extern bool ShowWindow(IntPtr hWnd, int nCmdShow);
[DllImport("user32.dll")] public static extern bool BringWindowToTop(IntPtr hWnd);
[DllImport("user32.dll")] public static extern IntPtr GetForegroundWindow();
[DllImport("user32.dll")] public static extern bool GetWindowRect(IntPtr hWnd, out RECT r);
[DllImport("user32.dll")] public static extern bool SetProcessDPIAware();
[DllImport("user32.dll", CharSet = CharSet.Unicode)] public static extern IntPtr FindWindow(string cls, IntPtr title);
"@
try { [void][Smoke.Win32]::SetProcessDPIAware() } catch { }

# Saves a PNG of the screen rectangle ($x,$y,$w,$h), or of the whole virtual screen if $w is 0.
function Save-Screen($name, $what, [int]$x = 0, [int]$y = 0, [int]$w = 0, [int]$h = 0) {
    $file = "$name.png"
    try {
        if ($w -le 0 -or $h -le 0) {
            $b = [System.Windows.Forms.SystemInformation]::VirtualScreen
            $x = $b.Left; $y = $b.Top; $w = $b.Width; $h = $b.Height
            $what = "$what (whole screen)"
        }
        $bmp = New-Object System.Drawing.Bitmap $w, $h
        $g = [System.Drawing.Graphics]::FromImage($bmp)
        $g.CopyFromScreen($x, $y, 0, 0, $bmp.Size)
        $bmp.Save((Join-Path $EvidenceDir $file), [System.Drawing.Imaging.ImageFormat]::Png)
        $g.Dispose(); $bmp.Dispose()
        Log "SCREENSHOT $file = $what [$w x $h at $x,$y]"
        return $true
    } catch {
        Warn "SCREENSHOT $file ($what) could not be captured: $($_.Exception.Message)"
        return $false
    }
}

# Brings $hwnd to the foreground and captures just that window.
function Shot-Window($name, $what, [IntPtr]$hwnd) {
    if ($hwnd -eq [IntPtr]::Zero) {
        Warn "SCREENSHOT $name.png ($what): no window found"
        return (Save-Screen $name "$what - FALLBACK, window not found, shows whatever is on screen")
    }
    try {
        [void][Smoke.Win32]::ShowWindow($hwnd, 3)   # SW_MAXIMIZE
        [void][Smoke.Win32]::BringWindowToTop($hwnd)
        [void][Smoke.Win32]::SetForegroundWindow($hwnd)
        Start-Sleep -Seconds 2
        if ([Smoke.Win32]::GetForegroundWindow() -ne $hwnd) { Warn "SCREENSHOT $name.png ($what): window is not in the foreground; another window may cover it" }
        $r = New-Object Smoke.Win32+RECT
        if (-not [Smoke.Win32]::GetWindowRect($hwnd, [ref]$r)) { throw "GetWindowRect failed" }
        $vs = [System.Windows.Forms.SystemInformation]::VirtualScreen
        $x = [Math]::Max($r.Left, $vs.Left); $y = [Math]::Max($r.Top, $vs.Top)
        $w = [Math]::Min($r.Right, $vs.Right) - $x; $h = [Math]::Min($r.Bottom, $vs.Bottom) - $y
        return (Save-Screen $name $what $x $y $w $h)
    } catch {
        Warn "SCREENSHOT $name.png ($what) failed: $($_.Exception.Message)"
        return $false
    }
}

# The taskbar, including the notification area (tray icons) at its right end.
function Shot-Taskbar($name, $what) {
    $tray = [Smoke.Win32]::FindWindow("Shell_TrayWnd", [IntPtr]::Zero)
    if ($tray -eq [IntPtr]::Zero) { Warn "SCREENSHOT $name.png ($what): taskbar not found"; return (Save-Screen $name "$what - FALLBACK") }
    $r = New-Object Smoke.Win32+RECT
    [void][Smoke.Win32]::GetWindowRect($tray, [ref]$r)
    return (Save-Screen $name $what $r.Left $r.Top ($r.Right - $r.Left) ($r.Bottom - $r.Top))
}

function Find-Edge {
    $c = @(
        (Join-Path "${env:ProgramFiles(x86)}" "Microsoft\Edge\Application\msedge.exe"),
        (Join-Path "$env:ProgramFiles" "Microsoft\Edge\Application\msedge.exe")
    ) | Where-Object { $_ -and (Test-Path $_) }
    return ($c | Select-Object -First 1)
}

# Opens $url in Edge with a fresh profile and no first-run experience, and returns the window handle.
function Open-InEdge($url) {
    $edge = Find-Edge
    if (-not $edge) { Warn "Microsoft Edge not found"; return [IntPtr]::Zero }
    $profile = Join-Path $env:RUNNER_TEMP ("edge-smoke-" + [guid]::NewGuid().ToString("N"))
    $edgeArgs = @("--user-data-dir=${profile}", "--no-first-run", "--no-default-browser-check", "--disable-features=msImplicitSignin", "--start-maximized", "--new-window", $url)
    Start-Process $edge -ArgumentList $edgeArgs | Out-Null
    for ($i = 0; $i -lt 30; $i++) {
        Start-Sleep -Seconds 1
        $w = @(Get-Process msedge -ErrorAction SilentlyContinue | Where-Object { $_.MainWindowHandle -ne 0 })
        if ($w.Count -gt 0) { Start-Sleep -Seconds 4; $w[0].Refresh(); return $w[0].MainWindowHandle }
    }
    Warn "no Edge window appeared for $url"
    return [IntPtr]::Zero
}


# ---- Install directory baseline (relative path + size + SHA256) ----
function Get-InstallSnapshot($root) {
    $snap = @{}
    $hashed = $true
    $rootFull = (Get-Item -LiteralPath $root).FullName.TrimEnd('\')
    foreach ($f in @(Get-ChildItem -LiteralPath $rootFull -Recurse -File -Force -ErrorAction Stop)) {
        $rel = $f.FullName.Substring($rootFull.Length).TrimStart('\')
        $sig = $null
        if ($hashed) {
            try { $sig = (Get-FileHash -LiteralPath $f.FullName -Algorithm SHA256 -ErrorAction Stop).Hash }
            catch {
                $hashed = $false
                Warn "cannot hash files under $rootFull ($($_.Exception.Message)); using size + LastWriteTimeUtc instead"
            }
        }
        if (-not $hashed) { $sig = "mtime:" + $f.LastWriteTimeUtc.Ticks }
        $snap[$rel] = "{0}|{1}" -f $f.Length, $sig
    }
    return $snap
}

# Returns the list of differences (added/removed/changed); empty means identical.
function Compare-InstallSnapshot($before, $after) {
    $diff = @()
    foreach ($k in $before.Keys) {
        if (-not $after.ContainsKey($k)) { $diff += "removed $k" }
        elseif ($after[$k] -ne $before[$k]) { $diff += "changed $k" }
    }
    foreach ($k in $after.Keys) { if (-not $before.ContainsKey($k)) { $diff += "added $k" } }
    return $diff
}

# ---- Console/terminal windows out of the way ----
function Minimize-Consoles {
    foreach ($n in "WindowsTerminal", "OpenConsole", "conhost", "powershell", "pwsh", "cmd") {
        foreach ($p in @(Get-Process -Name $n -ErrorAction SilentlyContinue)) {
            if ($p.MainWindowHandle -ne 0) { [void][Smoke.Win32]::ShowWindow($p.MainWindowHandle, 6) }   # SW_MINIMIZE
        }
    }
    Start-Sleep -Seconds 1
}

# Opens Start and searches for "Lomorage", so the screenshot shows whether it is installed.
function Shot-StartSearch($name, $what) {
    try {
        Minimize-Consoles
        Get-Process msedge -ErrorAction SilentlyContinue | Stop-Process -Force -ErrorAction SilentlyContinue
        [System.Windows.Forms.SendKeys]::SendWait("^{ESC}")
        Start-Sleep -Seconds 2
        [System.Windows.Forms.SendKeys]::SendWait("Lomorage")
        Start-Sleep -Seconds 3
        [void](Save-Screen $name $what)
        [System.Windows.Forms.SendKeys]::SendWait("{ESC}")
        Start-Sleep -Seconds 1
    } catch { Warn "SCREENSHOT $name.png ($what) failed: $($_.Exception.Message)" }
}

# ---- Tray: make the launcher's icon always visible, or open the overflow ----
function Show-TrayIcon {
    $promoted = 0
    $key = "HKCU:\Control Panel\NotifyIconSettings"
    try {
        foreach ($k in @(Get-ChildItem $key -ErrorAction SilentlyContinue)) {
            $p = Get-ItemProperty $k.PSPath -ErrorAction SilentlyContinue
            if ($p.ExecutablePath -and $p.ExecutablePath -like "*\lomorage.exe") {
                Set-ItemProperty $k.PSPath -Name IsPromoted -Value 1 -Type DWord
                $promoted++
                Log "tray: set IsPromoted=1 for $($p.ExecutablePath)"
            }
        }
    } catch { Warn "tray: NotifyIconSettings not usable: $($_.Exception.Message)" }
    if ($promoted -gt 0) { Start-Sleep -Seconds 2; return "promoted" }

    # Fallback: open the hidden-icons flyout with UI Automation.
    try {
        Add-Type -AssemblyName UIAutomationClient
        Add-Type -AssemblyName UIAutomationTypes
        $tray = [Smoke.Win32]::FindWindow("Shell_TrayWnd", [IntPtr]::Zero)
        $root = [System.Windows.Automation.AutomationElement]::FromHandle($tray)
        $btnType = New-Object System.Windows.Automation.PropertyCondition([System.Windows.Automation.AutomationElement]::ControlTypeProperty, [System.Windows.Automation.ControlType]::Button)
        foreach ($b in $root.FindAll([System.Windows.Automation.TreeScope]::Descendants, $btnType)) {
            $nm = $b.Current.Name
            $aid = $b.Current.AutomationId
            if ($aid -eq "SystemTrayIcon" -and $nm -match "hidden|overflow|Show") {
                $b.GetCurrentPattern([System.Windows.Automation.InvokePattern]::Pattern).Invoke()
                Log "tray: opened the hidden icons flyout ('$nm')"
                Start-Sleep -Seconds 2
                return "overflow"
            }
        }
        $names = @($root.FindAll([System.Windows.Automation.TreeScope]::Descendants, $btnType) | ForEach-Object { "$($_.Current.AutomationId):$($_.Current.Name)" })
        Warn "tray: no Lomorage NotifyIconSettings entry and no overflow button found; taskbar buttons: $($names -join ' | ')"
    } catch { Warn "tray: UI Automation failed: $($_.Exception.Message)" }
    return "none"
}

# Captures the taskbar, plus the overflow flyout above it when it is open.
function Shot-Tray($name, $what) {
    try {
        $tray = [Smoke.Win32]::FindWindow("Shell_TrayWnd", [IntPtr]::Zero)
        if ($tray -eq [IntPtr]::Zero) { Warn "SCREENSHOT $name.png ($what): taskbar not found"; return (Save-Screen $name "$what - FALLBACK") }
        $r = New-Object Smoke.Win32+RECT
        [void][Smoke.Win32]::GetWindowRect($tray, [ref]$r)
        $top = $r.Top
        $fly = [Smoke.Win32]::FindWindow("TopLevelWindowForOverflowXamlIsland", [IntPtr]::Zero)
        if ($fly -ne [IntPtr]::Zero) {
            $fr = New-Object Smoke.Win32+RECT
            if ([Smoke.Win32]::GetWindowRect($fly, [ref]$fr) -and $fr.Bottom -gt $fr.Top) { $top = [Math]::Min($top, $fr.Top); $what = "$what, with the hidden icons flyout" }
        }
        $vs = [System.Windows.Forms.SystemInformation]::VirtualScreen
        return (Save-Screen $name $what $r.Left ([Math]::Max($top, $vs.Top)) ($r.Right - $r.Left) ($r.Bottom - [Math]::Max($top, $vs.Top)))
    } catch { Warn "SCREENSHOT $name.png ($what) failed: $($_.Exception.Message)"; return $false }
}

# ---- Chrome DevTools Protocol (minimal client) ----
$script:cdpId = 0
function Cdp-Recv($ws) {
    $buf = New-Object byte[] 1048576
    $ms = New-Object System.IO.MemoryStream
    do {
        $seg = New-Object System.ArraySegment[byte] -ArgumentList (, $buf)
        $res = $ws.ReceiveAsync($seg, [Threading.CancellationToken]::None).GetAwaiter().GetResult()
        $ms.Write($buf, 0, $res.Count)
    } while (-not $res.EndOfMessage)
    return [Text.Encoding]::UTF8.GetString($ms.ToArray())
}
function Cdp-Send($ws, $method, $params) {
    $script:cdpId++
    $id = $script:cdpId
    $msg = @{ id = $id; method = $method; params = $params } | ConvertTo-Json -Compress -Depth 10
    $bytes = [Text.Encoding]::UTF8.GetBytes($msg)
    $seg = New-Object System.ArraySegment[byte] -ArgumentList (, $bytes)
    $ws.SendAsync($seg, [System.Net.WebSockets.WebSocketMessageType]::Text, $true, [Threading.CancellationToken]::None).GetAwaiter().GetResult() | Out-Null
    for ($i = 0; $i -lt 200; $i++) {
        $m = Cdp-Recv $ws | ConvertFrom-Json
        if ($m.id -eq $id) { return $m }
    }
    throw "no CDP reply to $method"
}
function Cdp-Eval($ws, $expr) {
    $m = Cdp-Send $ws "Runtime.evaluate" @{ expression = $expr; returnByValue = $true; awaitPromise = $true }
    if ($m.error) { throw "CDP error: $($m.error.message)" }
    return $m.result.result.value
}

# Opens Edge with CDP, signs the web UI in as the test user by putting the API login's token in
# sessionStorage (what static/lomo/js/login.js stores after the login form), opens /gallery and
# waits for a thumbnail to load. Returns the Edge window handle.
function Open-GalleryLoggedIn($user, $token, $userid) {
    $edge = Find-Edge
    if (-not $edge) { Warn "Microsoft Edge not found"; return [IntPtr]::Zero }
    Get-Process msedge -ErrorAction SilentlyContinue | Stop-Process -Force -ErrorAction SilentlyContinue
    Start-Sleep -Seconds 1
    $port = 9223
    $profile = Join-Path $env:RUNNER_TEMP ("edge-smoke-" + [guid]::NewGuid().ToString("N"))
    $edgeArgs = @("--user-data-dir=$profile", "--no-first-run", "--no-default-browser-check", "--start-maximized", "--remote-debugging-port=$port", "--new-window", "$base/")
    Start-Process $edge -ArgumentList $edgeArgs | Out-Null
    $hwnd = [IntPtr]::Zero
    for ($i = 0; $i -lt 30 -and $hwnd -eq [IntPtr]::Zero; $i++) {
        Start-Sleep -Seconds 1
        $w = @(Get-Process msedge -ErrorAction SilentlyContinue | Where-Object { $_.MainWindowHandle -ne 0 })
        if ($w.Count -gt 0) { $hwnd = $w[0].MainWindowHandle }
    }
    try {
        $target = $null
        for ($i = 0; $i -lt 20 -and -not $target; $i++) {
            try { $pages = @(Invoke-RestMethod -Uri "http://127.0.0.1:$port/json" -TimeoutSec 3 | ForEach-Object { $_ }); $target = (@($pages | Where-Object { $_.type -eq "page" -and $_.url -like "$base*" }) | Select-Object -First 1) } catch { }
            if (-not $target) { Start-Sleep -Seconds 1 }
        }
        if (-not $target) { throw "no debuggable Edge page at $base" }
        $ws = New-Object System.Net.WebSockets.ClientWebSocket
        $ws.ConnectAsync([Uri]$target.webSocketDebuggerUrl, [Threading.CancellationToken]::None).GetAwaiter().GetResult() | Out-Null
        $js = "sessionStorage.setItem('token', " + ($token | ConvertTo-Json) + "); sessionStorage.setItem('userid', " + (([string]$userid) | ConvertTo-Json) + "); sessionStorage.setItem('username', " + ($user | ConvertTo-Json) + "); location.href = '/gallery'; 'ok'"
        [void](Cdp-Eval $ws $js)
        $state = ""
        for ($i = 0; $i -lt 30; $i++) {
            Start-Sleep -Seconds 1
            try {
                $state = Cdp-Eval $ws "location.pathname + ' thumbnails=' + document.querySelectorAll('#links img').length + ' loaded=' + Array.from(document.querySelectorAll('#links img')).filter(function(i){return i.complete && i.naturalWidth > 0}).length"
            } catch { $state = "evaluating: $($_.Exception.Message)" }
            if ($state -match "loaded=([1-9]\d*)") { break }
        }
        Log "gallery in Edge: $state"
        if ($state -notmatch "loaded=([1-9]\d*)") { Warn "SCREENSHOT 04-gallery-after-upload.png: no loaded thumbnail after 30s ($state)" }
        $ws.Dispose()
    } catch { Warn "logging the web UI in through CDP failed: $($_.Exception.Message)" }
    Start-Sleep -Seconds 2
    if ($hwnd -ne [IntPtr]::Zero) { (Get-Process msedge -ErrorAction SilentlyContinue | Where-Object { $_.MainWindowHandle -ne 0 } | Select-Object -First 1).MainWindowHandle } else { $hwnd }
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

# Edge first-run experience off (CI run 1's 02-running.png showed only Edge's "Make Microsoft
# Edge your own" page). Policies need admin; the runner has it. The Edge the launcher opens by
# itself on first run then shows the Lomorage page too.
foreach ($key in "HKLM:\SOFTWARE\Policies\Microsoft\Edge", "HKCU:\SOFTWARE\Policies\Microsoft\Edge") {
    try {
        New-Item -Path $key -Force | Out-Null
        Set-ItemProperty -Path $key -Name HideFirstRunExperience -Value 1 -Type DWord
        Set-ItemProperty -Path $key -Name AutoImportAtFirstRun -Value 4 -Type DWord
        Log "Edge policies set at $key (HideFirstRunExperience=1, AutoImportAtFirstRun=4)"
    } catch { Warn "could not set Edge policies at $key : $($_.Exception.Message)" }
}
# Close Edge windows left over from the image so they don't cover the app.
Get-Process msedge -ErrorAction SilentlyContinue | Stop-Process -Force -ErrorAction SilentlyContinue

if (Wait-Status 1) { Fatal "port $Port already answers before install; the runner is not clean" }

# 1. Install
Add-AppxPackage -Path $Msix
$pkg = Get-AppxPackage -Name $IdentityName
if (-not $pkg) { Fatal "package $IdentityName not installed" }
Ok "installed $($pkg.PackageFullName) at $($pkg.InstallLocation)"
$appId = (Get-AppxPackageManifest $pkg).Package.Applications.Application.Id
$installFiles = @(Get-ChildItem -Recurse -File $pkg.InstallLocation).Count
Log "files in package: $installFiles"
$baseline = Get-InstallSnapshot $pkg.InstallLocation
Log "install directory baseline: $($baseline.Count) files (relative path, size, SHA256)"
if (Test-Path (Join-Path $pkg.InstallLocation "lomod\lomoupg.exe")) { Bad "lomoupg.exe is in the Store package" } else { Ok "no lomoupg.exe in the package" }
Shot-StartSearch "01-installed" "Start menu search for Lomorage right after install (expect the Lomorage app listed)"

# 2. Launch through the app's AUMID, as the Start menu does
Start-Process "explorer.exe" "shell:AppsFolder\$($pkg.PackageFamilyName)!$appId"
if (-not (Wait-Status 120)) { Collect-Logs $pkg (Join-Path ([Environment]::GetFolderPath("MyPictures")) "Lomorage"); [void](Save-Screen "02-launch-failed" "desktop after launch failed"); Fatal "lomod /status did not answer within 120s" }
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

# Evidence screenshots: the Lomorage web UI that the first run opens, then the tray.
Get-Process msedge -ErrorAction SilentlyContinue | Stop-Process -Force -ErrorAction SilentlyContinue
Start-Sleep -Seconds 1
$hwnd = Open-InEdge "$base/"
[void](Shot-Window "02-webui" "Lomorage web UI at $base/ in Edge (first-run setup page)" $hwnd)
$trayHow = Show-TrayIcon
[void](Shot-Tray "03-taskbar-tray" "taskbar with the notification area, Lomorage tray icon ($trayHow)")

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
$loginResp = Invoke-RestMethod -Uri "$base/login" -Headers @{ Authorization = "Basic $basic" }
$token = $loginResp.Token
$userid = $loginResp.Userid
if (-not $token) { Fatal "login returned no token" }
Ok "logged in"

# The committed fixture: generated gradient with a caption, plus EXIF capture time.
$photo = Join-Path $PSScriptRoot "testdata\synthetic-photo.jpg"
if (-not (Test-Path $photo)) { Fatal "missing fixture $photo" }
Copy-Item $photo (Join-Path $EvidenceDir "synthetic-photo.jpg") -Force
$sha1 = (Get-FileHash -Algorithm SHA1 $photo).Hash.ToLower()
Log "synthetic photo (with EXIF DateTimeOriginal) sha1 $sha1 ($((Get-Item $photo).Length) bytes)"

$auth = @{ Authorization = "token=$token" }
$up = Invoke-WebRequest -UseBasicParsing -Method Post -Uri "$base/asset/${sha1}?ext=jpg" -Headers $auth -InFile $photo -ContentType "application/octet-stream"
if ($up.StatusCode -eq 200) { Ok "upload accepted (HTTP 200)" } else { Fatal "upload returned HTTP $($up.StatusCode)" }
Set-Content -Path (Join-Path $EvidenceDir "upload-response.json") -Value $up.Content
if ($up.Content -match '"Date"\s*:\s*"([^"]+)"') { Log "lomod stored the asset with Date $($Matches[1])" }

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

$after = Get-InstallSnapshot $pkg.InstallLocation
$diff = @(Compare-InstallSnapshot $baseline $after)
if ($diff.Count -eq 0) { Ok "install directory unchanged since install ($($after.Count) files, same relative paths, sizes and content)" } else { Bad "install directory changed since install ($($diff.Count)): $($diff -join ', ')" }

Get-Process msedge -ErrorAction SilentlyContinue | Stop-Process -Force -ErrorAction SilentlyContinue
Start-Sleep -Seconds 1
$hwnd = Open-GalleryLoggedIn $user $token $userid
[void](Shot-Window "04-gallery-after-upload" "Lomorage gallery at $base/gallery, logged in as $user, after the upload" $hwnd)

# 4. A second launch must not start a second launcher
Start-Process "explorer.exe" "shell:AppsFolder\$($pkg.PackageFamilyName)!$appId"
Start-Sleep -Seconds 8
$n = @(Get-Process -Name lomorage -ErrorAction SilentlyContinue).Count
if ($n -eq 1) { Ok "second launch kept a single launcher" } else { Bad "$n launcher processes after a second launch" }
$trayHow = Show-TrayIcon
[void](Shot-Tray "05-taskbar-second-launch" "taskbar after the second launch (a single launcher), Lomorage tray icon ($trayHow)")

# 5. Uninstall
Collect-Logs $pkg $dataDir
Get-Process msedge -ErrorAction SilentlyContinue | Stop-Process -Force -ErrorAction SilentlyContinue
Get-Process -Name lomorage, lomod -ErrorAction SilentlyContinue | Stop-Process -Force -ErrorAction SilentlyContinue
Start-Sleep -Seconds 2
Remove-AppxPackage -Package $pkg.PackageFullName
if (Get-AppxPackage -Name $IdentityName) { Bad "package still installed after Remove-AppxPackage" } else { Ok "uninstalled" }
if (Wait-Status 3) { Bad "something still answers on port $Port after uninstall" } else { Ok "port $Port is free after uninstall" }
if ($onDisk.Count -ge 1 -and (Test-Path $onDisk[0].FullName)) { Ok "the user's photo library survives uninstall" } else { Bad "photo library gone after uninstall" }
Shot-StartSearch "06-uninstalled" "Start menu search for Lomorage after uninstall (expect no Lomorage app)"

Log ""
if ($script:failures -gt 0) { throw "$($script:failures) smoke check(s) failed" }
Log "SMOKE PASS"
