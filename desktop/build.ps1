param(
    [ValidatePattern('^\d+\.\d+\.\d+(?:-[0-9A-Za-z.]+)?$')]
    [string]$Version = '0.2.0-rc.6',
    [string]$Output = (Join-Path $PSScriptRoot 'bin/BoltCode.exe')
)

$ErrorActionPreference = 'Stop'
$PSNativeCommandUseErrorActionPreference = $true
$previousToolchain = $env:GOTOOLCHAIN
$previousVersion = $env:VITE_BOLTCODE_VERSION
$outputPath = $ExecutionContext.SessionState.Path.GetUnresolvedProviderPathFromPSPath($Output)

Push-Location -LiteralPath $PSScriptRoot
try {
    dotnet build 'automation/host/BoltCode.Automation.csproj' --nologo -c Release -o 'automation/host/dist'
    $env:VITE_BOLTCODE_VERSION = $Version
    Push-Location -LiteralPath 'frontend'
    try {
        npm ci --prefer-offline
        npm run build
    } finally {
        Pop-Location
    }
    $env:GOTOOLCHAIN = 'go1.26.10+auto'
    go run github.com/tc-hib/go-winres@v0.3.3 make --in winres.json --arch amd64 --out boltcode
    New-Item -ItemType Directory -Path (Split-Path -Parent $outputPath) -Force | Out-Null
    go build -tags production -trimpath -ldflags "-H windowsgui -s -w -X main.appVersion=$Version" -o $outputPath .
} finally {
    $env:GOTOOLCHAIN = $previousToolchain
    $env:VITE_BOLTCODE_VERSION = $previousVersion
    Pop-Location
}
$ErrorActionPreference = 'Stop'
