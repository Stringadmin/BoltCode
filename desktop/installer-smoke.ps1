param(
    [Parameter(Mandatory)][string]$NsisPath,
    [Parameter(Mandatory)][string]$Portable
)

$ErrorActionPreference = 'Stop'
$PSNativeCommandUseErrorActionPreference = $true
$portablePath = (Resolve-Path -LiteralPath $Portable).Path
$fixtureCode = [guid]::NewGuid().ToString('N').Substring(0, 12)
$fixture = Join-Path ([IO.Path]::GetTempPath()) "BoltCodeInstaller-$fixtureCode"
$installed = Join-Path $fixture 'Installed App'
$oldFiles = Join-Path $fixture 'Previous'
$registry = "HKCU:\Software\Microsoft\Windows\CurrentVersion\Uninstall\BoltCode.Test.$fixtureCode"
New-Item -ItemType Directory -Path $oldFiles | Out-Null
Copy-Item -LiteralPath (Join-Path $env:SystemRoot 'System32/cmd.exe') -Destination (Join-Path $oldFiles 'BoltCode.exe')
foreach ($name in @('LICENSE.txt', 'noto-sans-sc-OFL.txt', 'webview2-sdk-LICENSE.txt', 'webview2-sdk-NOTICE.txt')) {
    Copy-Item -LiteralPath (Join-Path $portablePath $name) -Destination $oldFiles
}

function New-FixtureSetup([string]$Version, [string]$Files) {
    $setup = Join-Path $fixture "setup-$Version.exe"
    & $NsisPath /V1 /INPUTCHARSET UTF8 "/DPRODUCT_NAME=BoltCode Setup Test $fixtureCode" "/DPRODUCT_KEY=BoltCode.Test.$fixtureCode" "/DAPP_VERSION=$Version" "/DAPP_NUMERIC_VERSION=$Version.0" "/DAPP_FOLDER=$Files" "/DSETUP_FILE=$setup" (Join-Path $PSScriptRoot 'installer.nsi') | Out-Host
    return $setup
}

function Invoke-Setup([string]$Program, [string[]]$Arguments) {
    $process = Start-Process -FilePath $Program -ArgumentList $Arguments -WorkingDirectory $fixture -WindowStyle Hidden -Wait -PassThru
    if ($process.ExitCode -ne 0) { throw "Installer operation failed with exit $($process.ExitCode)." }
}

$first = New-FixtureSetup '0.1.0' $oldFiles
$upgrade = New-FixtureSetup '0.1.1' $portablePath
try {
    Invoke-Setup $first @('/S', "/D=$installed")
    if ((Get-ItemProperty -LiteralPath $registry).DisplayVersion -ne '0.1.0') { throw 'Initial install did not register the version.' }
    $path = Join-Path $installed 'BoltCode.exe'
    if ((Get-FileHash -LiteralPath $path).Hash -ne (Get-FileHash -LiteralPath (Join-Path $oldFiles 'BoltCode.exe')).Hash) {
        throw 'Initial install did not extract the expected file.'
    }
    $sentinel = Join-Path $installed 'user-owned.txt'
    Set-Content -LiteralPath $sentinel -Value 'keep'
    Invoke-Setup $upgrade @('/S', "/D=$installed")
    if ((Get-ItemProperty -LiteralPath $registry).DisplayVersion -ne '0.1.1') { throw 'Upgrade did not register the new version.' }
    if ((Get-FileHash -LiteralPath $path).Hash -ne (Get-FileHash -LiteralPath (Join-Path $portablePath 'BoltCode.exe')).Hash) {
        throw 'Upgrade did not replace the executable.'
    }
    if ((Get-Content -LiteralPath $sentinel) -ne 'keep') { throw 'Upgrade changed an unrelated file.' }
    Invoke-Setup (Join-Path $installed 'Uninstall.exe') @('/S', "_?=$installed")
    if ((Test-Path -LiteralPath $path) -or (Test-Path -LiteralPath $registry)) { throw 'Uninstall did not remove the application registration and executable.' }
    if ((Get-Content -LiteralPath $sentinel) -ne 'keep') { throw 'Uninstall changed an unrelated file.' }
    Write-Output 'Installed and upgraded in an isolated Windows directory. Verified exact executable hashes and preservation of unrelated files after uninstall.'
} finally {
    if (Test-Path -LiteralPath $registry) {
        $uninstaller = Join-Path $installed 'Uninstall.exe'
        if (Test-Path -LiteralPath $uninstaller) { Invoke-Setup $uninstaller @('/S', "_?=$installed") }
    }
}
