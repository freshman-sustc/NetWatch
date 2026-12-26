#Requires -Version 5.1
[CmdletBinding()]
param(
    [switch]$SkipInstall,
    [switch]$UITest
)
$ErrorActionPreference = 'Stop'
function Assert-LastExit([string]$Step) {
    if ($LASTEXITCODE -ne 0) { throw "$Step failed ($LASTEXITCODE)" }
}

$oldCGO = $env:CGO_ENABLED
$oldArch = $env:GOARCH
Push-Location (Split-Path -Parent $PSScriptRoot)
try {
    $env:CGO_ENABLED = '0'
    $env:GOARCH = 'amd64'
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

    go tool go-winres make --arch amd64
    Assert-LastExit 'PE resources'
    go vet -tags 'desktop,production' ./...
    Assert-LastExit 'go vet'
    go test -tags 'desktop,production' -count=1 ./...
    Assert-LastExit 'go test'
    New-Item -ItemType Directory -Force -Path build | Out-Null
    go build -tags 'desktop,production' -trimpath -ldflags '-s -w -H windowsgui' -o build/NetWatch.exe .
    Assert-LastExit 'Go build'
    & "$PSScriptRoot/notices.ps1"
    $version = (Get-Content -Raw ui/package.json | ConvertFrom-Json).version
    $zip = "NetWatch-v$version-windows-x64.zip"
    Copy-Item -LiteralPath 'docs/QuickStart.txt' -Destination 'build/QuickStart.txt' -Force
    Push-Location build
    try {
        Compress-Archive -LiteralPath 'NetWatch.exe','THIRD-PARTY-NOTICES.txt','QuickStart.txt' -DestinationPath $zip -Force
        $hashes = foreach ($file in @('NetWatch.exe',$zip)) {
            $hash = (Get-FileHash -LiteralPath $file -Algorithm SHA256).Hash.ToLowerInvariant()
            "$hash  $file"
        }
        $hashes | Set-Content -Encoding ASCII -LiteralPath SHA256SUMS.txt
        Write-Output $hashes
    } finally { Pop-Location }
} finally {
    Pop-Location
    $env:GOARCH = $oldArch
    $env:CGO_ENABLED = $oldCGO
}
