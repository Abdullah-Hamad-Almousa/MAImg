[CmdletBinding()]
param(
    [Parameter(Mandatory)]
    [ValidateSet('amd64', 'arm64')]
    [string] $Architecture,

    [Parameter(Mandatory)]
    [string] $Binary,

    [Parameter(Mandatory)]
    [string] $OutputDirectory
)

$ErrorActionPreference = 'Stop'

function Find-Makensis {
    $command = Get-Command makensis.exe -CommandType Application -ErrorAction SilentlyContinue
    if ($command) {
        return $command.Source
    }

    $installRoots = ${env:ProgramFiles(x86)}, $env:ProgramFiles, $env:ProgramW6432
    foreach ($root in $installRoots) {
        if ($root) {
            $candidate = Join-Path $root 'NSIS/makensis.exe'
            if (Test-Path -LiteralPath $candidate -PathType Leaf) {
                return $candidate
            }
        }
    }
}

$repository = (Resolve-Path (Join-Path $PSScriptRoot '../..')).Path
$version = (Get-Content -Raw (Join-Path $repository 'VERSION')).Trim()
if ($version -cnotmatch '^\d+\.\d+\.\d+$') {
    throw 'VERSION must contain a numeric major.minor.patch version.'
}

$appBinary = (Resolve-Path -LiteralPath $Binary).Path
$outputPath = $ExecutionContext.SessionState.Path.GetUnresolvedProviderPathFromPSPath($OutputDirectory)
New-Item -ItemType Directory -Force -Path $outputPath | Out-Null
$installer = Join-Path $outputPath "MAImg-windows-$Architecture-setup.exe"

$compiler = Find-Makensis
if (!$compiler -and $env:GITHUB_ACTIONS -eq 'true') {
    # The windows-2025 runner image ships Chocolatey without NSIS.
    choco install nsis.install --version=3.13.0 --yes --no-progress
    if ($LASTEXITCODE -ne 0) {
        throw "Chocolatey failed to install NSIS (exit code $LASTEXITCODE)."
    }
    $compiler = Find-Makensis
}
if (!$compiler) {
    throw 'Could not find makensis.exe. Install NSIS or add its directory to PATH.'
}

# Microsoft Evergreen Standalone links for offline setup.
$linkId = @{ amd64 = '2124701'; arm64 = '2099616' }[$Architecture]
$tempDirectory = New-Item -ItemType Directory -Path (Join-Path ([System.IO.Path]::GetTempPath()) ([guid]::NewGuid().ToString()))
try {
    $runtimeInstaller = Join-Path $tempDirectory.FullName 'WebView2RuntimeSetup.exe'
    Invoke-WebRequest -Uri "https://go.microsoft.com/fwlink/?linkid=$linkId" -OutFile $runtimeInstaller -MaximumRedirection 5
    $signature = Get-AuthenticodeSignature -FilePath $runtimeInstaller
    if ($signature.Status -ne 'Valid' -or $signature.SignerCertificate.GetNameInfo('SimpleName', $false) -ne 'Microsoft Corporation') {
        throw 'The WebView2 Runtime installer must have a valid Microsoft signature.'
    }

    $arguments = @(
        '/WX'
        "/DAPP_VERSION=$version"
        "/DAPP_ARCH=$Architecture"
        "/DAPP_BINARY=$appBinary"
        "/DRUNTIME_INSTALLER=$runtimeInstaller"
        "/DOUTPUT_FILE=$installer"
        "/DLICENSE_FILE=$(Join-Path $repository 'LICENSE')"
        "/DNOTICES_FILE=$(Join-Path $repository 'THIRD_PARTY_NOTICES.txt')"
        (Join-Path $PSScriptRoot 'installer.nsi')
    )
    & $compiler @arguments
    if ($LASTEXITCODE -ne 0 -or !(Test-Path -LiteralPath $installer -PathType Leaf)) {
        throw 'Failed to build the MAImg installer.'
    }
} finally {
    Remove-Item -LiteralPath $tempDirectory.FullName -Recurse -Force
}
