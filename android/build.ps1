param(
    [string]$SdkRoot = $env:ANDROID_HOME,
    [string]$JavaHome = $env:JAVA_HOME,
    [string]$BuildToolsVersion = '37.0.0',
    [string]$Output = (Join-Path $PSScriptRoot 'dist/BoltCode-Android-0.1.0-preview.1.apk')
)

$ErrorActionPreference = 'Stop'
$PSNativeCommandUseErrorActionPreference = $true
if (!$SdkRoot) { throw 'Specify -SdkRoot or set ANDROID_HOME.' }
if (!$JavaHome) { throw 'Specify -JavaHome or set JAVA_HOME.' }
$SdkRoot = (Resolve-Path -LiteralPath $SdkRoot).Path
$JavaHome = (Resolve-Path -LiteralPath $JavaHome).Path
$tools = Join-Path $SdkRoot "build-tools/$BuildToolsVersion"
$platform = Join-Path $SdkRoot 'platforms/android-35/android.jar'
$manifest = Join-Path $PSScriptRoot 'app/src/main/AndroidManifest.xml'
$sources = Join-Path $PSScriptRoot 'app/src/main/java'
$resources = Join-Path $PSScriptRoot 'app/src/main/res'
$work = Join-Path $PSScriptRoot ('dist/build-' + [guid]::NewGuid().ToString('N'))
$appData = Join-Path $env:LOCALAPPDATA 'BoltCode/AndroidPreview'
$zxing = Join-Path $appData 'zxing-core-3.5.4.jar'
$zxingURL = 'https://repo.maven.apache.org/maven2/com/google/zxing/core/3.5.4/core-3.5.4.jar'
$zxingHash = '71DE5D89341B5FCF5DD89DA7F44E84D825D0E084CDF3EC77C9ABE26B0F0CEB13'
New-Item -ItemType Directory -Path $appData,$work,"$work/java","$work/classes","$work/dex","$work/assets" -Force | Out-Null
$previousJavaHome = $env:JAVA_HOME
try {
    $env:JAVA_HOME = $JavaHome
    if (!(Test-Path -LiteralPath $zxing -PathType Leaf)) {
        Invoke-WebRequest -Uri $zxingURL -OutFile "$work/zxing.jar"
        if ((Get-FileHash -LiteralPath "$work/zxing.jar").Hash -ne $zxingHash) { throw 'Unexpected ZXing JAR checksum.' }
        Copy-Item -LiteralPath "$work/zxing.jar" -Destination $zxing
    }
    if ((Get-FileHash -LiteralPath $zxing).Hash -ne $zxingHash) { throw 'Unexpected ZXing JAR checksum.' }
    Copy-Item -LiteralPath (Join-Path $PSScriptRoot 'licenses/ZXing-LICENSE.txt') -Destination "$work/assets"
    Copy-Item -LiteralPath (Join-Path $PSScriptRoot '../LICENSE') -Destination "$work/assets/BoltCode-LICENSE.txt"
    & "$tools/aapt2.exe" compile --dir $resources -o "$work/resources.zip"
    & "$tools/aapt2.exe" link -I $platform --manifest $manifest --java "$work/java" -A "$work/assets" -o "$work/base.apk" "$work/resources.zip"
    $javaFiles = @((Get-ChildItem -LiteralPath $sources,"$work/java" -Recurse -Filter '*.java').FullName)
    & "$JavaHome/bin/javac.exe" -encoding UTF-8 --release 8 -classpath "$platform;$zxing" -d "$work/classes" @javaFiles
    & "$JavaHome/bin/jar.exe" cf "$work/classes.jar" -C "$work/classes" .
    & "$tools/d8.bat" --min-api 26 --lib $platform --output "$work/dex" "$work/classes.jar" $zxing
    Push-Location -LiteralPath "$work/dex"
    try {
        $dexFiles = @((Get-ChildItem -Filter '*.dex').Name)
        & "$tools/aapt.exe" add "$work/base.apk" @dexFiles
    } finally {
        Pop-Location
    }
    & "$tools/zipalign.exe" -f 4 "$work/base.apk" "$work/aligned.apk"
    $key = Join-Path $appData 'developer-preview.keystore'
    if (!(Test-Path -LiteralPath $key)) {
        & "$JavaHome/bin/keytool.exe" -genkeypair -keystore $key -storepass android -keypass android -alias boltcode-preview -keyalg RSA -keysize 2048 -validity 10000 -dname 'CN=BoltCode Android Preview'
    }
    $outputPath = $ExecutionContext.SessionState.Path.GetUnresolvedProviderPathFromPSPath($Output)
    New-Item -ItemType Directory -Path (Split-Path -Parent $outputPath) -Force | Out-Null
    & "$tools/apksigner.bat" sign --ks $key --ks-key-alias boltcode-preview --ks-pass pass:android --key-pass pass:android --out $outputPath "$work/aligned.apk"
    & "$tools/apksigner.bat" verify --verbose $outputPath
    Get-Item -LiteralPath $outputPath | Select-Object FullName,Length
} finally {
    $env:JAVA_HOME = $previousJavaHome
    $resolved = (Resolve-Path -LiteralPath $work).Path
    $buildRoot = (Resolve-Path -LiteralPath (Join-Path $PSScriptRoot 'dist')).Path
    if ((Split-Path -Parent $resolved) -eq $buildRoot -and (Split-Path -Leaf $resolved) -like 'build-*') {
        Remove-Item -LiteralPath $resolved -Recurse -Force
    }
}
