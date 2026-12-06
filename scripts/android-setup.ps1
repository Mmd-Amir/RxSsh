# RX SSH - installs the Android build toolchain (Windows, PowerShell).
#
# Installs (official sources only):
#   - Microsoft OpenJDK 17                      (winget)
#   - Android SDK command-line tools            (dl.google.com)
#   - platform-tools, platforms;android-35, build-tools;35.0.0, NDK 27
#   - Gradle 8.11.1                             (services.gradle.org)
#   - gomobile / gobind                         (golang.org/x/mobile)
#
# Default SDK folder: %LOCALAPPDATA%\Android\Sdk. Gradle goes to %LOCALAPPDATA%\Gradle.
# Re-running is safe: finished parts are skipped.
$ErrorActionPreference = "Stop"
$ProgressPreference = "SilentlyContinue"

$sdk = Join-Path $env:LOCALAPPDATA "Android\Sdk"
$gradleVersion = "8.11.1"
$gradleHome = Join-Path $env:LOCALAPPDATA "Gradle\gradle-$gradleVersion"
$ndkVersion = "27.2.12479018"

function Refresh-Path {
    $env:Path = [Environment]::GetEnvironmentVariable("Path", "Machine") + ";" + [Environment]::GetEnvironmentVariable("Path", "User") + ";$env:USERPROFILE\go\bin"
}

# ---------------------------------------------------------------- JDK 17
# Portable Microsoft OpenJDK zip in the user profile: no administrator rights.
$jdkRoot = Join-Path $env:LOCALAPPDATA "Programs\MicrosoftJDK"
$jdk = Get-ChildItem $jdkRoot -Directory -Filter "jdk-17*" -ErrorAction SilentlyContinue | Select-Object -First 1
if (-not $jdk) {
    Write-Host "==> Downloading Microsoft OpenJDK 17 (portable)" -ForegroundColor Cyan
    $zip = Join-Path $env:TEMP "microsoft-jdk-17.zip"
    Invoke-WebRequest "https://aka.ms/download-jdk/microsoft-jdk-17-windows-x64.zip" -OutFile $zip -UseBasicParsing
    New-Item -ItemType Directory -Force $jdkRoot | Out-Null
    Expand-Archive $zip -DestinationPath $jdkRoot -Force
    Remove-Item $zip -Force
    $jdk = Get-ChildItem $jdkRoot -Directory -Filter "jdk-17*" | Select-Object -First 1
}
if (-not $jdk) { throw "JDK 17 not found after download" }
$env:JAVA_HOME = $jdk.FullName
$env:Path = (Join-Path $env:JAVA_HOME "bin") + ";" + $env:Path
[Environment]::SetEnvironmentVariable("JAVA_HOME", $env:JAVA_HOME, "User")
Write-Host "JAVA_HOME = $env:JAVA_HOME"

# ---------------------------------------------------------------- SDK command-line tools
$sdkmanager = Join-Path $sdk "cmdline-tools\latest\bin\sdkmanager.bat"
if (-not (Test-Path $sdkmanager)) {
    Write-Host "==> Downloading Android SDK command-line tools" -ForegroundColor Cyan
    [xml]$repo = (Invoke-WebRequest "https://dl.google.com/android/repository/repository2-3.xml" -UseBasicParsing).Content
    # "cmdline-tools;latest" is the stable channel's current release.
    $pkg = $repo.SelectNodes("//remotePackage[@path='cmdline-tools;latest']") | Select-Object -First 1
    $url = $pkg.archives.archive | Where-Object { $_.'host-os' -eq "windows" } | ForEach-Object { $_.complete.url } | Select-Object -First 1
    if (-not $url) { throw "could not find the command-line tools download" }
    $zip = Join-Path $env:TEMP "android-cmdline-tools.zip"
    Invoke-WebRequest "https://dl.google.com/android/repository/$url" -OutFile $zip -UseBasicParsing
    $tmp = Join-Path $env:TEMP "android-cmdline-tools"
    Remove-Item -Recurse -Force $tmp -ErrorAction SilentlyContinue
    Expand-Archive $zip -DestinationPath $tmp
    New-Item -ItemType Directory -Force (Join-Path $sdk "cmdline-tools") | Out-Null
    Remove-Item -Recurse -Force (Join-Path $sdk "cmdline-tools\latest") -ErrorAction SilentlyContinue
    Move-Item (Join-Path $tmp "cmdline-tools") (Join-Path $sdk "cmdline-tools\latest")
    Remove-Item $zip -Force
}
$env:ANDROID_HOME = $sdk
$env:ANDROID_SDK_ROOT = $sdk
[Environment]::SetEnvironmentVariable("ANDROID_HOME", $sdk, "User")

# ---------------------------------------------------------------- SDK packages
# Native tools print progress on stderr; judge them by exit code only
# (Windows PowerShell 5.1 would otherwise stop on those lines).
$ErrorActionPreference = "Continue"
Write-Host "==> Installing SDK packages (accepting licences)" -ForegroundColor Cyan
$yes = ("y`n" * 30)
$yes | & $sdkmanager --sdk_root=$sdk --licenses 2>&1 | Out-Null
& $sdkmanager --sdk_root=$sdk "platform-tools" "platforms;android-35" "build-tools;35.0.0" "ndk;$ndkVersion" 2>&1 | ForEach-Object { "$_" } | Select-String -NotMatch "^\[=*" | Out-Host
if ($LASTEXITCODE -ne 0) { throw "sdkmanager failed (exit code $LASTEXITCODE)" }
$ErrorActionPreference = "Stop"
$env:ANDROID_NDK_HOME = Join-Path $sdk "ndk\$ndkVersion"
[Environment]::SetEnvironmentVariable("ANDROID_NDK_HOME", $env:ANDROID_NDK_HOME, "User")

# ---------------------------------------------------------------- Gradle
if (-not (Test-Path (Join-Path $gradleHome "bin\gradle.bat"))) {
    Write-Host "==> Downloading Gradle $gradleVersion" -ForegroundColor Cyan
    $zip = Join-Path $env:TEMP "gradle-$gradleVersion-bin.zip"
    Invoke-WebRequest "https://services.gradle.org/distributions/gradle-$gradleVersion-bin.zip" -OutFile $zip -UseBasicParsing
    New-Item -ItemType Directory -Force (Split-Path $gradleHome) | Out-Null
    Expand-Archive $zip -DestinationPath (Split-Path $gradleHome) -Force
    Remove-Item $zip -Force
}
[Environment]::SetEnvironmentVariable("GRADLE_HOME", $gradleHome, "User")

# ---------------------------------------------------------------- gomobile
Refresh-Path
Write-Host "==> Installing gomobile" -ForegroundColor Cyan
$ErrorActionPreference = "Continue"
go install golang.org/x/mobile/cmd/gomobile@latest 2>&1 | ForEach-Object { "$_" }
go install golang.org/x/mobile/cmd/gobind@latest 2>&1 | ForEach-Object { "$_" }
& "$env:USERPROFILE\go\bin\gomobile.exe" init 2>&1 | ForEach-Object { "$_" }
if ($LASTEXITCODE -ne 0) { throw "gomobile init failed (exit code $LASTEXITCODE)" }
$ErrorActionPreference = "Stop"

Write-Host "==> Android toolchain ready" -ForegroundColor Green
Write-Host "    JAVA_HOME        $env:JAVA_HOME"
Write-Host "    ANDROID_HOME     $sdk"
Write-Host "    ANDROID_NDK_HOME $env:ANDROID_NDK_HOME"
Write-Host "    Gradle           $gradleHome"
