# Cross-compile FamilyAgent Server single binaries (Windows/Linux amd64 & arm64)
# and collect Android APKs + SHA-256 checksums into the unified root ./bin/ directory.
param(
    [switch]$BuildAndroid,
    [string]$Version = "v0.2.0",
    [int]$VersionCode = 2
)

$ErrorActionPreference = "Stop"
if (-not (Get-Command go -ErrorAction SilentlyContinue)) {
    $env:Path = "C:\Program Files\Go\bin;" + $env:Path
}

$root = Split-Path -Parent $PSScriptRoot
$serverDir = Join-Path $root "server"
$androidDir = Join-Path $root "android"
$outDir = Join-Path $root "bin"
New-Item -ItemType Directory -Force $outDir | Out-Null

$commit = "local"
try {
    $gitHash = (git -C $root rev-parse --short HEAD 2>$null)
    if ($gitHash) { $commit = $gitHash.Trim() }
} catch {}
$buildTime = (Get-Date).ToUniversalTime().ToString("yyyy-MM-ddTHH:mm:ssZ")
$verPkg = "github.com/kbkkb/FamilyAgent/server/internal/version"
$ldflags = "-s -w -X $verPkg.Version=$Version -X $verPkg.Commit=$commit -X $verPkg.BuildTime=$buildTime"

Push-Location $serverDir
try {
    $targets = @(
        @{ GOOS = "windows"; GOARCH = "amd64"; Out = "familyagent-server-windows-amd64.exe" },
        @{ GOOS = "linux";   GOARCH = "amd64"; Out = "familyagent-server-linux-amd64" },
        @{ GOOS = "linux";   GOARCH = "arm64"; Out = "familyagent-server-linux-arm64" }
    )

    foreach ($t in $targets) {
        Write-Host "Building $($t.Out) ($Version) ..."
        $env:CGO_ENABLED = "0"
        $env:GOOS = $t.GOOS
        $env:GOARCH = $t.GOARCH
        go build -ldflags="$ldflags" -o (Join-Path $outDir $t.Out) ./cmd/server
        if ($LASTEXITCODE -ne 0) { throw "Go build failed for $($t.Out)" }
    }
} finally {
    Remove-Item Env:GOOS -ErrorAction SilentlyContinue
    Remove-Item Env:GOARCH -ErrorAction SilentlyContinue
    Remove-Item Env:CGO_ENABLED -ErrorAction SilentlyContinue
    Pop-Location
}

if ($BuildAndroid) {
    if (-not $env:JAVA_HOME) {
        $jdk17 = "C:\Program Files\Eclipse Adoptium\jdk-17.0.17.10-hotspot"
        if (Test-Path $jdk17) { $env:JAVA_HOME = $jdk17 }
    }
    Push-Location $androidDir
    try {
        .\gradlew.bat assembleDebug assembleRelease "-PappVersionName=$($Version.TrimStart('v'))" "-PappVersionCode=$VersionCode" --no-daemon
        if ($LASTEXITCODE -ne 0) { throw "Gradle build failed with exit code $LASTEXITCODE" }
    } finally {
        Pop-Location
    }
}

$relApk = Join-Path $androidDir "app\build\outputs\apk\release\app-release.apk"
$dbgApk = Join-Path $androidDir "app\build\outputs\apk\debug\app-debug.apk"
if (Test-Path $relApk) { Copy-Item $relApk (Join-Path $outDir "familyagent-android-release.apk") -Force }
if (Test-Path $dbgApk) { Copy-Item $dbgApk (Join-Path $outDir "familyagent-android-debug.apk") -Force }

# Generate SHA-256 checksums.txt for GitHub Release verification
$releaseFiles = @(
    "familyagent-server-windows-amd64.exe",
    "familyagent-server-linux-amd64",
    "familyagent-server-linux-arm64",
    "familyagent-android-release.apk"
)
$checksumLines = @()
foreach ($rf in $releaseFiles) {
    $full = Join-Path $outDir $rf
    if (Test-Path $full) {
        $h = (Get-FileHash -Path $full -Algorithm SHA256).Hash.ToLower()
        $checksumLines += "$h  $rf"
    }
}
if ($checksumLines.Count -gt 0) {
    Set-Content -Path (Join-Path $outDir "checksums.txt") -Value $checksumLines -Encoding Ascii
}

Write-Host "`nUnified build artifacts in ${outDir}:"
Get-ChildItem $outDir | Select-Object Name, @{Name="SizeMB";Expression={[math]::Round($_.Length/1MB, 2)}}
