# Rouse installer for Windows 10/11. Run in PowerShell as administrator.
#
#   Install (no Hub, sign in with Tailscale):
#                      & ([scriptblock]::Create((irm https://github.com/Yozway/Rouse/releases/latest/download/install.ps1)))
#   Join a Hub:        & ([scriptblock]::Create((irm .../install.ps1))) -Hub http://old-phone:8765 -Code ABCD-EFGH-JK
#   Make this the Hub: & ([scriptblock]::Create((irm .../install.ps1))) -AsHub
#   Remove:            & ([scriptblock]::Create((irm .../install.ps1))) -Uninstall
#
# Output is plain ASCII: Windows PowerShell 5.1 garbles other characters
# when the script is downloaded with irm.
param(
    [string]$Hub = "",
    [string]$Code = "",
    [switch]$AsHub,
    [switch]$Uninstall,
    [string]$Version = "latest"
)
$ErrorActionPreference = "Stop"
$ProgressPreference = "SilentlyContinue"
$Repo = "Yozway/Rouse"
$Dir = Join-Path $env:ProgramFiles "Rouse"
$Exe = Join-Path $Dir "rouse.exe"

function Say($m) { Write-Host "> $m" -ForegroundColor Yellow }
function Ok($m) { Write-Host "OK $m" -ForegroundColor Green }
function Die($m) { Write-Host "X $m" -ForegroundColor Red; exit 1 }

$admin = ([Security.Principal.WindowsPrincipal][Security.Principal.WindowsIdentity]::GetCurrent()).IsInRole([Security.Principal.WindowsBuiltInRole]::Administrator)
if (-not $admin) { Die "Open PowerShell as administrator (right-click Start -> Terminal (Admin)) and run the command again." }

if ($Uninstall) {
    if (Test-Path $Exe) { & $Exe service uninstall }
    Get-NetFirewallRule -DisplayName "Rouse*" -ErrorAction SilentlyContinue | Remove-NetFirewallRule
    Remove-Item -Recurse -Force $Dir -ErrorAction SilentlyContinue
    Ok "Rouse removed. Settings stay in $env:ProgramData\Rouse; delete that folder to forget this device."
    exit 0
}

$arch = if ($env:PROCESSOR_ARCHITECTURE -eq "ARM64") { "arm64" } else { "amd64" }
$asset = "rouse-windows-$arch.exe"
$base = if ($Version -eq "latest") { "https://github.com/$Repo/releases/latest/download" } else { "https://github.com/$Repo/releases/download/$Version" }
$tmp = Join-Path $env:TEMP ("rouse-" + [guid]::NewGuid())
New-Item -ItemType Directory -Path $tmp | Out-Null
try {
    Say "Downloading Rouse for Windows ($arch)..."
    [Net.ServicePointManager]::SecurityProtocol = [Net.SecurityProtocolType]::Tls12
    Invoke-WebRequest "$base/$asset" -OutFile "$tmp\rouse.exe" -UseBasicParsing
    Invoke-WebRequest "$base/SHA256SUMS.txt" -OutFile "$tmp\SHA256SUMS.txt" -UseBasicParsing
    $line = Get-Content "$tmp\SHA256SUMS.txt" | Where-Object { $_ -match " $([regex]::Escape($asset))$" } | Select-Object -First 1
    if (-not $line) { Die "$asset isn't listed in SHA256SUMS.txt." }
    $want = ($line -split "\s+")[0].ToLower()
    $got = (Get-FileHash "$tmp\rouse.exe" -Algorithm SHA256).Hash.ToLower()
    if ($want -ne $got) { Die "The download is damaged (checksum mismatch). Try again." }
    Ok "Download verified"

    if (Test-Path $Exe) { & $Exe service stop 2>$null | Out-Null }
    New-Item -ItemType Directory -Force -Path $Dir | Out-Null
    Copy-Item "$tmp\rouse.exe" $Exe -Force
    Unblock-File $Exe
    # Add to PATH for `rouse status` etc.
    $mp = [Environment]::GetEnvironmentVariable("Path", "Machine")
    if ($mp -notlike "*$Dir*") { [Environment]::SetEnvironmentVariable("Path", "$mp;$Dir", "Machine") }
    Ok "Installed $(& $Exe version)"

    # Firewall: only private networks and the Tailscale range. Never public networks.
    Get-NetFirewallRule -DisplayName "Rouse*" -ErrorAction SilentlyContinue | Remove-NetFirewallRule
    New-NetFirewallRule -DisplayName "Rouse (private networks)" -Direction Inbound -Program $Exe -Action Allow -Protocol TCP -LocalPort 8765 -Profile Private | Out-Null
    New-NetFirewallRule -DisplayName "Rouse (Tailscale)" -Direction Inbound -Program $Exe -Action Allow -Protocol TCP -LocalPort 8765 -RemoteAddress 100.64.0.0/10 -Profile Any | Out-Null
    Ok "Firewall opened for private networks and Tailscale only"

    if ($Code) {
        if (-not $Hub) { Die "-Code needs -Hub too." }
        & $Exe enroll $Hub $Code
        if ($LASTEXITCODE -ne 0) { exit 1 }
        & $Exe service install
    } elseif ($AsHub) {
        & $Exe service install --hub
        Start-Sleep 3
        # rouse.exe is a windowed program, so read the code from its file.
        $codeFile = Join-Path $env:ProgramData "Rouse\setup-code"
        if (Test-Path $codeFile) { Ok ("Setup code: " + (Get-Content $codeFile -Raw).Trim() + "  (open http://localhost:8765 to create the owner account)") }
    } else {
        & $Exe service install --peer
        if ($LASTEXITCODE -ne 0) { exit 1 }
        if (-not (Test-Path (Join-Path $env:ProgramFiles "Tailscale\tailscale.exe"))) {
            Say "Install Tailscale (tailscale.com/download) and sign in, so your other devices can reach this PC."
        }
        Ok "Open http://localhost:8765 here, or this PC's Tailscale name with :8765 from your other devices. Rouse signs you in with Tailscale."
    }
    if (-not (Get-Command ffmpeg -ErrorAction SilentlyContinue)) {
        Say "Tip: install ffmpeg (winget install Gyan.FFmpeg) for smoother remote desktop (H.264)."
    }
    Say "For Wake-on-LAN: turn off Fast Startup (Control Panel -> Power Options -> Choose what the power buttons do)."
    Ok "Done. This PC shows up in your dashboard in a few seconds."
} finally {
    Remove-Item -Recurse -Force $tmp -ErrorAction SilentlyContinue
}
