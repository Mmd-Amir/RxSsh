# RX SSH - Android build script (Windows, PowerShell).
#
# Produces build\bin\RX-SSH-<version>.apk: one universal APK for Android 5.0+
# with native code for every Android CPU type (arm64-v8a, armeabi-v7a,
# x86_64, x86). Run scripts\android-setup.ps1 once first.
#
# Steps: shared assets -> Go core (.aar via gomobile) -> release signing key
# (created once in android\keystore, keep it safe) -> Gradle release build.
param([switch]$SkipCore)

$ErrorActionPreference = "Stop"
Set-Location (Split-Path -Parent $PSScriptRoot)
$root = (Get-Location).Path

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

# ---------------------------------------------------------------- environment
$env:Path = [Environment]::GetEnvironmentVariable("Path", "Machine") + ";" + [Environment]::GetEnvironmentVariable("Path", "User") + ";$env:USERPROFILE\go\bin"
foreach ($v in "JAVA_HOME", "ANDROID_HOME", "ANDROID_NDK_HOME", "GRADLE_HOME") {
    $val = [Environment]::GetEnvironmentVariable($v, "User")
    if (-not $val) { throw "$v is not set; run scripts\android-setup.ps1 first" }
    Set-Item "env:$v" $val
}
$env:Path = "$env:JAVA_HOME\bin;$env:GRADLE_HOME\bin;" + $env:Path
$sdkDir = $env:ANDROID_HOME -replace '\\', '/'
Set-Content -Encoding ASCII "android\local.properties" "sdk.dir=$sdkDir"

$wailsJson = Get-Content "wails.json" -Raw -Encoding UTF8 | ConvertFrom-Json
$version = "$($wailsJson.info.productVersion)".Trim()
Write-Host "==> RX SSH Android $version" -ForegroundColor Cyan

# ---------------------------------------------------------------- assets
Write-Host "==> assets (font, icons, terminal)" -ForegroundColor Cyan
if (-not (Test-Path "frontend\node_modules\@xterm\xterm")) {
    Push-Location frontend
    try { Invoke-Tool npm @("install", "--no-audit", "--no-fund") "npm install" } finally { Pop-Location }
}
Invoke-Tool python @("scripts\android_assets.py") "android assets"

# ---------------------------------------------------------------- Go core
if (-not $SkipCore) {
    Write-Host "==> Go core for arm, arm64, x86, x86_64 (gomobile)" -ForegroundColor Cyan
    New-Item -ItemType Directory -Force "android\app\libs" | Out-Null
    Invoke-Tool gomobile @("bind", "-target=android", "-androidapi", "21", "-javapkg", "app.rxssh.go", "-trimpath",
        "-ldflags", "-s -w -X rxssh/internal/config.Version=$version",
        "-o", "android\app\libs\rxcore.aar", "./mobile/rxcore") "gomobile bind"
}

# ---------------------------------------------------------------- signing key
$ks = "android\keystore"
if (-not (Test-Path "$ks\release.jks")) {
    Write-Host "==> creating release signing key (android\keystore - back it up!)" -ForegroundColor Yellow
    New-Item -ItemType Directory -Force $ks | Out-Null
    $bytes = New-Object byte[] 24
    [Security.Cryptography.RandomNumberGenerator]::Create().GetBytes($bytes)
    $pw = [Convert]::ToBase64String($bytes) -replace '[^A-Za-z0-9]', 'x'
    Invoke-Tool keytool @("-genkeypair", "-keystore", "$ks\release.jks", "-storetype", "PKCS12", "-alias", "rxssh",
        "-keyalg", "RSA", "-keysize", "4096", "-validity", "36500", "-storepass", $pw, "-keypass", $pw,
        "-dname", "CN=RX SSH, O=RX SSH") "keytool"
    @("storeFile=keystore/release.jks", "storePassword=$pw", "keyAlias=rxssh", "keyPassword=$pw") | Set-Content -Encoding ASCII "$ks\keystore.properties"
}

# ---------------------------------------------------------------- Gradle
Write-Host "==> Gradle assembleRelease" -ForegroundColor Cyan
Invoke-Tool "$env:GRADLE_HOME\bin\gradle.bat" @("-p", "android", "--no-daemon", "--console=plain", ":app:assembleRelease") "gradle"

$apk = "android\app\build\outputs\apk\release\app-release.apk"
if (-not (Test-Path $apk)) { throw "APK not found: $apk" }
New-Item -ItemType Directory -Force "build\bin" | Out-Null
$outName = "RX-SSH-$version.apk"
Copy-Item $apk "build\bin\$outName" -Force
$h = (Get-FileHash "build\bin\$outName" -Algorithm SHA256).Hash.ToLower()
"$h *$outName" | Set-Content -Encoding ASCII "build\bin\$outName.sha256"
Write-Host "==> Done: build\bin\$outName" -ForegroundColor Green
