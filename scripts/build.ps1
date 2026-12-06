# RX SSH - Windows build script.
#
# Produces, in build\bin:
#   RX SSH.exe                       the app (Windows x64, GUI subsystem, no console)
#   RX-SSH-Setup-<version>.exe       per-user installer (needs NSIS; skipped with a warning if missing)
#   RX-SSH-<version>-portable.zip    portable build (exe + "portable" marker: data stays next to the exe)
#   SHA256SUMS.txt                   checksums of the release files
#
# The version comes from wails.json (info.productVersion) and is stamped into
# the exe, the Setup and the About screen.
#
# Usage (from the project root, in PowerShell):
#   .\scripts\build.ps1                 # full release build
#   .\scripts\build.ps1 -NoInstaller    # exe only (skip Setup and portable zip)
#   .\scripts\build.ps1 -WebView2 embed # embed the WebView2 bootstrapper in the exe
#   .\scripts\build.ps1 -Portable       # also put a "portable" marker next to build\bin\RX SSH.exe
#   .\scripts\build.ps1 -Clean          # clean frontend\dist and build\bin first
param(
    [ValidateSet("download", "embed", "browser", "error")]
    [string]$WebView2 = "download",
    [switch]$Portable,
    [switch]$Clean,
    [switch]$Upx,
    [switch]$NoInstaller
)

$ErrorActionPreference = "Stop"
Set-Location (Split-Path -Parent $PSScriptRoot)
$root = (Get-Location).Path

# Runs a native tool and fails only on a non-zero exit code. Tools such as
# go, npm and wails print progress on stderr; with ErrorActionPreference=Stop,
# Windows PowerShell 5.1 would turn those lines into terminating errors when
# output is redirected.
function Invoke-Tool {
    param([string]$Exe, [string[]]$ToolArgs, [string]$What)
    $old = $ErrorActionPreference
    $ErrorActionPreference = "Continue"
    try {
        & $Exe @ToolArgs 2>&1 | ForEach-Object { "$_" }
        $code = $LASTEXITCODE
    } finally {
        $ErrorActionPreference = $old
    }
    if ($code -ne 0) { throw "$What failed (exit code $code)" }
}

function Need($cmd, $hint) {
    if (-not (Get-Command $cmd -ErrorAction SilentlyContinue)) {
        Write-Error "'$cmd' was not found. $hint"
    }
}
Need go    "Install Go 1.23+ from https://go.dev/dl/"
Need node  "Install Node.js 20.19+ from https://nodejs.org/"
Need wails "Run: go install github.com/wailsapp/wails/v2/cmd/wails@latest"

# ---------------------------------------------------------------- version
$wailsJson = Get-Content "wails.json" -Raw -Encoding UTF8 | ConvertFrom-Json
$version = "$($wailsJson.info.productVersion)".Trim()
if ($version -notmatch '^\d+\.\d+\.\d+$') { throw "wails.json info.productVersion must look like 1.2.3 (got '$version')" }
$version4 = "$version.0"
Write-Host "==> RX SSH $version" -ForegroundColor Cyan

if ($Clean) {
    Remove-Item -Recurse -Force "build\bin" -ErrorAction SilentlyContinue
    Remove-Item -Recurse -Force "frontend\dist" -ErrorAction SilentlyContinue
}
# go:embed needs the folder to exist before the Go build.
New-Item -ItemType Directory -Force "frontend\dist" | Out-Null
if (-not (Test-Path "frontend\dist\.gitkeep")) { New-Item -ItemType File "frontend\dist\.gitkeep" | Out-Null }
New-Item -ItemType Directory -Force "build\bin" | Out-Null

Write-Host "==> go mod tidy" -ForegroundColor Cyan
Invoke-Tool go @("mod", "tidy") "go mod tidy"

Write-Host "==> npm install" -ForegroundColor Cyan
Push-Location frontend
try { Invoke-Tool npm @("install", "--no-audit", "--no-fund") "npm install" } finally { Pop-Location }

# ---------------------------------------------------------------- app exe
# The previous exe may still be running (Windows locks it). A running exe can be
# renamed but not deleted, so move it aside instead of failing; leftovers from
# earlier builds are removed once they are no longer in use.
$exe = "build\bin\RX SSH.exe"
Get-ChildItem "build\bin" -Filter "RX SSH.*.old.exe" -ErrorAction SilentlyContinue | ForEach-Object {
    try { Remove-Item $_.FullName -Force -ErrorAction Stop } catch {}
}
if (Test-Path $exe) {
    try { Remove-Item $exe -Force -ErrorAction Stop }
    catch {
        $aside = "RX SSH.$(Get-Date -Format 'yyyyMMdd-HHmmss').old.exe"
        Rename-Item $exe $aside
        Write-Host "RX SSH is running; old exe moved aside as build\bin\$aside (restart the app to use the new build)" -ForegroundColor Yellow
    }
}

# -skipbindings: the frontend calls window.go.app.<Struct>.<Method> by name (src/lib/api.ts),
# so generated wailsjs files are not needed. Skipping generation also avoids the
# "package ... without types was imported" crash of older Wails CLIs on newer Go releases.
# Portable binary for every 64-bit Windows 10/11 PC:
#  - GOAMD64=v1: baseline x86-64 instructions only, so it runs on any Intel or
#    AMD 64-bit CPU (old or new); Windows on ARM runs it through x64 emulation.
#  - CGO_ENABLED=0: pure Go (no C runtime/DLL dependency); Wails' WebView2
#    loader, SQLite (modernc) and the tray are all pure Go on Windows.
$env:GOOS = "windows"
$env:GOARCH = "amd64"
$env:GOAMD64 = "v1"
$env:CGO_ENABLED = "0"
$ldflags = "-s -w -X rxssh/internal/config.Version=$version"
$wailsArgs = @("build", "-skipbindings", "-platform", "windows/amd64", "-webview2", $WebView2, "-trimpath", "-ldflags", $ldflags)
if ($Upx) { $wailsArgs += "-upx" }
Write-Host "==> wails $($wailsArgs -join ' ')" -ForegroundColor Cyan
Invoke-Tool wails $wailsArgs "wails build"

if ($Portable) {
    New-Item -ItemType File -Force "build\bin\portable" | Out-Null
    Write-Host "Portable marker created: data will be stored in build\bin\data" -ForegroundColor Yellow
}

if ($NoInstaller) {
    Write-Host "==> Done: $exe" -ForegroundColor Green
    return
}

# ---------------------------------------------------------------- release files
$released = @()

# Setup (NSIS)
$makensis = (Get-Command makensis -ErrorAction SilentlyContinue).Source
if (-not $makensis) {
    foreach ($p in @("${env:ProgramFiles(x86)}\NSIS\makensis.exe", "$env:ProgramFiles\NSIS\makensis.exe")) {
        if (Test-Path $p) { $makensis = $p; break }
    }
}
$setupName = "RX-SSH-Setup-$version.exe"
if ($makensis) {
    Get-ChildItem "build\bin" -Filter "RX-SSH-Setup-*.exe" -ErrorAction SilentlyContinue | Remove-Item -Force -ErrorAction SilentlyContinue
    $srcExe = Join-Path $root $exe
    $outFile = Join-Path $root "build\bin\$setupName"
    Write-Host "==> makensis ($setupName)" -ForegroundColor Cyan
    Invoke-Tool $makensis @("/V2", "/INPUTCHARSET", "UTF8", "/DVERSION=$version", "/DVERSION4=$version4", "/DSRC_EXE=$srcExe", "/DOUT_FILE=$outFile", "build\windows\installer\rxssh.nsi") "makensis"
    $released += $setupName
} else {
    Write-Host "NSIS not found: Setup skipped. Install it with: winget install --id NSIS.NSIS -e" -ForegroundColor Yellow
}

# Portable zip: the exe plus a "portable" marker, so data lives in .\data next to it.
$zipName = "RX-SSH-$version-portable.zip"
$stage = Join-Path $env:TEMP "rxssh-portable-$version"
Remove-Item -Recurse -Force $stage -ErrorAction SilentlyContinue
New-Item -ItemType Directory -Force "$stage\RX SSH" | Out-Null
Copy-Item $exe "$stage\RX SSH\RX SSH.exe"
New-Item -ItemType File -Force "$stage\RX SSH\portable" | Out-Null
Get-ChildItem "build\bin" -Filter "RX-SSH-*-portable.zip" -ErrorAction SilentlyContinue | Remove-Item -Force -ErrorAction SilentlyContinue
# Entries are added one by one with standard "/" names; Compress-Archive and
# ZipFile.CreateFromDirectory on Windows PowerShell 5.1 write "\" instead.
Add-Type -AssemblyName System.IO.Compression
Add-Type -AssemblyName System.IO.Compression.FileSystem
$zipPath = Join-Path $root "build\bin\$zipName"
$zip = [IO.Compression.ZipFile]::Open($zipPath, [IO.Compression.ZipArchiveMode]::Create)
try {
    Get-ChildItem $stage -Recurse -File | ForEach-Object {
        $entry = $_.FullName.Substring($stage.Length + 1).Replace('\', '/')
        [void][IO.Compression.ZipFileExtensions]::CreateEntryFromFile($zip, $_.FullName, $entry, [IO.Compression.CompressionLevel]::Optimal)
    }
} finally { $zip.Dispose() }
Remove-Item -Recurse -Force $stage -ErrorAction SilentlyContinue
$released += $zipName

# Checksums (sha256sum format, verifiable with: Get-FileHash <file> -Algorithm SHA256)
$sums = foreach ($f in $released) {
    $h = (Get-FileHash "build\bin\$f" -Algorithm SHA256).Hash.ToLower()
    "$h *$f"
}
[IO.File]::WriteAllLines((Join-Path $root "build\bin\SHA256SUMS.txt"), [string[]]$sums)

Write-Host "==> Done (v$version):" -ForegroundColor Green
Write-Host "    build\bin\RX SSH.exe"
foreach ($f in $released) { Write-Host "    build\bin\$f" }
Write-Host "    build\bin\SHA256SUMS.txt"
