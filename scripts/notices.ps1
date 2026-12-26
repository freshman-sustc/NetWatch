# Build the attribution file from modules linked into the release binary.
$ErrorActionPreference = 'Stop'
function Get-DependencyNotice([string]$Package, [string]$Folder) {
    $files = Get-ChildItem -LiteralPath $Folder -File | Where-Object { $_.Name -match '^(LICENSE|COPYING|NOTICE)([-.].+)?$' }
    if (-not $files) { throw "Missing license for $Package" }
    foreach ($file in $files) {
        "=== $Package - $($file.Name) ==="
        [IO.File]::ReadAllText($file.FullName)
        ""
    }
}
Push-Location (Split-Path -Parent $PSScriptRoot)
try {
    $list = go list -tags 'desktop,production' -deps -f '{{with .Module}}{{if not .Main}}{{.Path}}|{{.Version}}|{{.Dir}}{{end}}{{end}}' .
    if ($LASTEXITCODE -ne 0) { throw "go list failed" }
    $notices = @(
        'NetWatch - third-party notices'
        ''
        Get-DependencyNotice 'Go' (go env GOROOT)
        foreach ($entry in ($list | Sort-Object -Unique)) {
            if (-not $entry) { continue }
            $name,$version,$folder = $entry.Split('|')
            Get-DependencyNotice "$name $version" $folder
            if ($name -eq 'github.com/wailsapp/go-webview2') {
                Get-DependencyNotice 'WebView2 Loader' "$folder/webviewloader"
            }
        }
        foreach ($name in 'react','react-dom','scheduler','lucide-react') {
            $folder = "ui/node_modules/$name"
            $version = (Get-Content -Raw -LiteralPath "$folder/package.json" | ConvertFrom-Json).version
            Get-DependencyNotice "$name $version" $folder
        }
    )
    $notices | Set-Content -LiteralPath build/THIRD-PARTY-NOTICES.txt -Encoding UTF8
} finally { Pop-Location }
