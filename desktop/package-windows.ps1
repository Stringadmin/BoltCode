param(
    [ValidatePattern('^\d+\.\d+\.\d+(?:-[0-9A-Za-z.]+)?$')]
    [string]$Version = '0.1.0-beta.3',
    [string]$NsisPath,
    [string]$Output = (Join-Path $PSScriptRoot "dist/windows/$Version")
)

$ErrorActionPreference = 'Stop'
$PSNativeCommandUseErrorActionPreference = $true
$root = Split-Path -Parent $PSScriptRoot
$out = $ExecutionContext.SessionState.Path.GetUnresolvedProviderPathFromPSPath($Output)
if (-not $NsisPath) {
    $command = Get-Command makensis.exe -ErrorAction SilentlyContinue
    $NsisPath = if ($command) { $command.Source } else { Join-Path (${env:ProgramFiles(x86)}) 'NSIS/makensis.exe' }
}
if (-not (Test-Path -LiteralPath $NsisPath -PathType Leaf)) { throw '找不到 makensis.exe。请通过 -NsisPath 指定 NSIS 编译器。' }
New-Item -ItemType Directory -Path $out -Force | Out-Null
$portable = Join-Path $out 'portable'
$binary = Join-Path $portable 'BoltCode.exe'
$license = Join-Path $portable 'LICENSE.txt'
$fontLicense = Join-Path $portable 'noto-sans-sc-OFL.txt'
& (Join-Path $PSScriptRoot 'build.ps1') -Version $Version -Output $binary
Copy-Item -LiteralPath (Join-Path $root 'LICENSE') -Destination $license
Copy-Item -LiteralPath (Join-Path $PSScriptRoot 'frontend/public/licenses/noto-sans-sc-OFL.txt') -Destination $fontLicense
$webviewNotices = foreach ($name in @('webview2-sdk-LICENSE.txt', 'webview2-sdk-NOTICE.txt')) {
    $path = Join-Path $portable $name
    Copy-Item -LiteralPath (Join-Path $PSScriptRoot "automation/host/dist/$name") -Destination $path
    $path
}
$installer = Join-Path $out "BoltCode-Setup-$Version-x64.exe"
$numeric = ($Version -split '-')[0] + '.0'
& $NsisPath /INPUTCHARSET UTF8 "/DAPP_VERSION=$Version" "/DAPP_NUMERIC_VERSION=$numeric" "/DAPP_FOLDER=$portable" "/DSETUP_FILE=$installer" (Join-Path $PSScriptRoot 'installer.nsi')
$archive = Join-Path $out "BoltCode-$Version-win-x64.zip"
Compress-Archive -LiteralPath (@($binary, $license, $fontLicense) + $webviewNotices) -DestinationPath $archive -Force
$hashes = foreach ($path in @($installer, $archive)) {
    $file = Get-FileHash -LiteralPath $path -Algorithm SHA256
    '{0}  {1}' -f $file.Hash.ToLowerInvariant(), (Split-Path $path -Leaf)
}
$hashes | Set-Content -LiteralPath (Join-Path $out 'SHA256SUMS.txt') -Encoding ascii
Get-Item -LiteralPath $installer, $archive, (Join-Path $out 'SHA256SUMS.txt') | Select-Object FullName, Length
