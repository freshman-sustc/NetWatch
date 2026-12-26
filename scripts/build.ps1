#Requires -Version 5.1
[CmdletBinding()]
param(
    [switch]$SkipInstall,
    [switch]$UITest,
    [switch]$NativeUITest,
    [ValidateSet('amd64', 'arm64')][string]$Arch = (go env GOHOSTARCH)
)
$ErrorActionPreference = 'Stop'
function Assert-LastExit([string]$Step) {
    if ($LASTEXITCODE -ne 0) { throw "$Step failed ($LASTEXITCODE)" }
}
function Invoke-PackageCheck([string]$Executable, [string]$Flag) {
    $proc = Start-Process -FilePath $Executable -ArgumentList $Flag -WindowStyle Hidden -PassThru
    if (-not $proc.WaitForExit(75000)) { throw "$Flag timed out" }
    if ($proc.ExitCode -ne 0) { throw "$Flag failed ($($proc.ExitCode))" }
    Write-Output "$Flag passed on windows/$Arch"
}

$oldCGO = $env:CGO_ENABLED
$oldArch = $env:GOARCH
Push-Location (Split-Path -Parent $PSScriptRoot)
try {
    $env:CGO_ENABLED = '0'
    $hostArch = go env GOHOSTARCH
    $env:GOARCH = $hostArch
    $name = if ($Arch -eq 'amd64') { 'x64' } else { 'arm64' }
    $out = "build/windows-$name"
    if ($NativeUITest -and $Arch -ne $hostArch) { throw 'Native desktop tests require a matching host.' }
    if ((go env GOOS) -ne 'windows') { throw 'Use a Windows host to build the desktop app.' }
    go mod download
    Assert-LastExit 'Go modules'
    go mod verify
    Assert-LastExit 'Module verification'
    Push-Location ui
    try {
        if (-not $SkipInstall) {
            npm.cmd ci --no-fund --no-audit
            Assert-LastExit 'npm ci'
        }
        npm.cmd run build
        Assert-LastExit 'TypeScript and Vite'
        if ($UITest) {
            npm.cmd test
            Assert-LastExit 'Playwright'
        }
    } finally { Pop-Location }

    go tool go-winres make --arch $Arch
    Assert-LastExit 'PE resources'
    go vet -tags 'desktop,production' ./...
    Assert-LastExit 'go vet'
    go test -tags 'desktop,production' -count=1 ./...
    Assert-LastExit 'go test'
    $env:GOARCH = $Arch
    New-Item -ItemType Directory -Force -Path $out, 'build/release' | Out-Null
    go build -tags 'desktop,production' -trimpath -ldflags '-s -w -H windowsgui' -o "$out/NetWatch.exe" .
    Assert-LastExit 'Go build'
    node scripts/notices.mjs 'desktop,production' "$out/THIRD-PARTY-NOTICES.txt"
    Assert-LastExit 'Third-party notices'
    if ($Arch -eq $hostArch) {
        Invoke-PackageCheck "$out/NetWatch.exe" '--self-test'
        if ($NativeUITest) { Invoke-PackageCheck "$out/NetWatch.exe" '--check-ui' }
    }
    $version = (Get-Content -Raw ui/package.json | ConvertFrom-Json).version
    $zip = "build/release/NetWatch-v$version-windows-$name.zip"
    Copy-Item -LiteralPath 'docs/QuickStart.txt' -Destination "$out/QuickStart.txt" -Force
    Compress-Archive -LiteralPath "$out/NetWatch.exe","$out/THIRD-PARTY-NOTICES.txt","$out/QuickStart.txt" -DestinationPath $zip -Force
    Get-FileHash -LiteralPath $zip -Algorithm SHA256
} finally {
    Pop-Location
    $env:GOARCH = $oldArch
    $env:CGO_ENABLED = $oldCGO
}
