param(
    [string]$ClientRepository = 'Vendicated/Vencord',
    [string]$UpdateRepository = 'Vencord/Installer',
    [string]$Channel = '',
    [string]$CompilerDirectory = 'C:\msys64\ucrt64\bin',
    [switch]$CliOnly
)
$ErrorActionPreference = 'Stop'
foreach ($repository in @($ClientRepository, $UpdateRepository)) {
    if ($repository -notmatch '^[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+$') { throw 'Invalid release repository' }
}
if ($Channel -and $Channel -notmatch '^[A-Za-z0-9_.-]+$') { throw 'Invalid release channel' }
$revision = (& git -C $PSScriptRoot rev-parse --short HEAD).Trim()
if ($LASTEXITCODE -ne 0) { throw 'Could not resolve installer revision' }
$version = if ($Channel) { $Channel } else { 'Unknown' }
$linker = "-s -w -X main.VencordRepository=$ClientRepository -X main.InstallerRepository=$UpdateRepository -X main.ReleaseChannel=$Channel -X vencordinstaller/buildinfo.InstallerGitHash=$revision -X vencordinstaller/buildinfo.InstallerTag=$version"
$savedPath = $env:PATH
$savedCgo = $env:CGO_ENABLED
$savedCC = $env:CC
$savedCXX = $env:CXX
$savedFlags = $env:CGO_LDFLAGS_ALLOW
Push-Location -LiteralPath $PSScriptRoot
try {
    New-Item -ItemType Directory -Force build | Out-Null
    $env:CGO_ENABLED = '0'
    & go build -tags cli -ldflags $linker -o build/VencordInstallerCli.exe .
    if ($LASTEXITCODE -ne 0) { throw 'CLI build failed' }
    if (-not $CliOnly) {
        $env:CC = Join-Path $CompilerDirectory 'gcc.exe'
        $env:CXX = Join-Path $CompilerDirectory 'g++.exe'
        if (-not (Test-Path -LiteralPath $env:CC)) { throw 'Set CompilerDirectory to the installed MinGW compiler bin directory.' }
        $env:PATH = "$CompilerDirectory;$savedPath"
        $env:CGO_ENABLED = '1'
        $env:CGO_LDFLAGS_ALLOW = '-l:.*'
        & go build -tags static -ldflags "$linker -H=windowsgui -extldflags=-static" -o build/VencordInstaller.exe .
        if ($LASTEXITCODE -ne 0) { throw 'GUI build failed' }
    }
} finally {
    Pop-Location
    $env:PATH = $savedPath
    $env:CGO_ENABLED = $savedCgo
    $env:CC = $savedCC
    $env:CXX = $savedCXX
    $env:CGO_LDFLAGS_ALLOW = $savedFlags
}
