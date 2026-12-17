<#
.SYNOPSIS
    Test, build, and package wopen release artifacts.

.DESCRIPTION
    Produces everything the GitHub Release workflow uploads:

      wopen_<version>_windows_amd64.zip      versioned build (open.exe + docs)
      wopen_windows_amd64.zip                same zip under a stable name for
                                             .../releases/latest/download/...
      wopen_<version>_windows_arm64.zip / wopen_windows_arm64.zip
      wopen_<version>_winget-manifests.zip   rendered WinGet manifests
      wopen.json                             rendered Scoop manifest for this version
      SHA256SUMS.txt                         SHA-256 of every zip (sha256sum format)

.PARAMETER Version
    Release version, with or without a leading "v" (for example 1.0.0 or v1.0.0).

.PARAMETER OutDir
    Output directory. Default: <repo>\dist\release

.PARAMETER SkipTests
    Skip "go vet" and "go test" (useful for quick local re-packaging).

.EXAMPLE
    ./scripts/package.ps1 -Version v1.0.0
#>
[CmdletBinding()]
param(
    [Parameter(Mandatory = $true)][string]$Version,
    [string]$OutDir = '',
    [switch]$SkipTests
)

Set-StrictMode -Version Latest
$ErrorActionPreference = 'Stop'

$ver = $Version.Trim().TrimStart('v', 'V')
if ($ver -notmatch '^\d+\.\d+\.\d+([\-+][0-9A-Za-z.\-]+)?$') {
    throw "Invalid version '$Version'. Expected something like 1.0.0 or v1.0.0."
}

$Root = Split-Path -Parent $PSScriptRoot
if ($OutDir -eq '') { $OutDir = Join-Path $Root 'dist\release' }
$OutDir = [System.IO.Path]::GetFullPath($OutDir)

$goCmd = Get-Command go -ErrorAction SilentlyContinue
if (-not $goCmd) { throw 'Go toolchain not found in PATH.' }
$go = $goCmd.Source
$utf8NoBom = New-Object System.Text.UTF8Encoding($false)

function Write-Utf8NoBom {
    param([string]$Path, [string]$Text)
    [System.IO.File]::WriteAllText($Path, $Text, $utf8NoBom)
}

function Render-Template {
    param([string]$TemplatePath, [string]$DestinationPath, [hashtable]$Tokens)
    $text = [System.IO.File]::ReadAllText($TemplatePath, [System.Text.Encoding]::UTF8)
    foreach ($key in $Tokens.Keys) {
        $text = $text.Replace("@@$key@@", [string]$Tokens[$key])
    }
    if ($text -match '@@[A-Z0-9_]+@@') {
        throw "Unreplaced token $($Matches[0]) in template $TemplatePath"
    }
    $parent = Split-Path -Parent $DestinationPath
    if (-not (Test-Path -LiteralPath $parent -PathType Container)) {
        New-Item -ItemType Directory -Force -Path $parent | Out-Null
    }
    Write-Utf8NoBom -Path $DestinationPath -Text $text
}

if (Test-Path -LiteralPath $OutDir) { Remove-Item -LiteralPath $OutDir -Recurse -Force }
New-Item -ItemType Directory -Force -Path $OutDir | Out-Null

$buildRoot = Join-Path ([System.IO.Path]::GetTempPath()) ('wopen-package-' + [Guid]::NewGuid().ToString('N'))
New-Item -ItemType Directory -Force -Path $buildRoot | Out-Null

Push-Location $Root
try {
    if (-not $SkipTests) {
        Write-Host '==> go vet ./...'
        & $go vet ./...
        if ($LASTEXITCODE -ne 0) { throw "go vet failed (exit code $LASTEXITCODE)." }
        Write-Host '==> go test ./...'
        & $go test ./...
        if ($LASTEXITCODE -ne 0) { throw "go test failed (exit code $LASTEXITCODE)." }
    }

    $zipHashes = @{}
    foreach ($arch in @('amd64', 'arm64')) {
        Write-Host "==> Building windows/$arch ..."
        $stage = Join-Path $buildRoot "stage_$arch"
        New-Item -ItemType Directory -Force -Path $stage | Out-Null
        $env:GOOS = 'windows'
        $env:GOARCH = $arch
        $env:CGO_ENABLED = '0'
        & $go build -trimpath -ldflags "-s -w -X main.version=$ver" -o (Join-Path $stage 'open.exe') ./cmd/open
        if ($LASTEXITCODE -ne 0) { throw "go build failed for windows/$arch (exit code $LASTEXITCODE)." }
        foreach ($doc in @('README.md', 'README.zh-CN.md', 'LICENSE')) {
            Copy-Item -LiteralPath (Join-Path $Root $doc) -Destination $stage -Force
        }
        $versionedName = "wopen_${ver}_windows_${arch}.zip"
        $stableName    = "wopen_windows_${arch}.zip"
        $versionedZip  = Join-Path $OutDir $versionedName
        $stableZip     = Join-Path $OutDir $stableName
        Compress-Archive -Path (Join-Path $stage '*') -DestinationPath $versionedZip -CompressionLevel Optimal -Force
        Copy-Item -LiteralPath $versionedZip -Destination $stableZip -Force
        $zipHashes[$versionedName] = (Get-FileHash -LiteralPath $versionedZip -Algorithm SHA256).Hash.ToLowerInvariant()
        $zipHashes[$stableName]    = (Get-FileHash -LiteralPath $stableZip -Algorithm SHA256).Hash.ToLowerInvariant()
    }
    Remove-Item Env:GOOS, Env:GOARCH, Env:CGO_ENABLED -ErrorAction SilentlyContinue

    $tokens = @{
        VERSION      = $ver
        SHA256_AMD64 = $zipHashes["wopen_${ver}_windows_amd64.zip"]
        SHA256_ARM64 = $zipHashes["wopen_${ver}_windows_arm64.zip"]
    }

    Write-Host '==> Rendering Scoop manifest ...'
    Render-Template -TemplatePath (Join-Path $Root 'packaging\scoop\wopen.json') -DestinationPath (Join-Path $OutDir 'wopen.json') -Tokens $tokens

    Write-Host '==> Rendering WinGet manifests ...'
    $wingetStage = Join-Path $buildRoot 'winget'
    $wingetDir   = Join-Path $wingetStage "manifests\a\AndySze\wopen\$ver"
    $templateDir = Join-Path $Root 'packaging\winget'
    foreach ($tpl in @(Get-ChildItem -LiteralPath $templateDir -Filter '*.yaml' -File)) {
        Render-Template -TemplatePath $tpl.FullName -DestinationPath (Join-Path $wingetDir $tpl.Name) -Tokens $tokens
    }
    $wingetZip = Join-Path $OutDir "wopen_${ver}_winget-manifests.zip"
    Compress-Archive -Path (Join-Path $wingetStage 'manifests') -DestinationPath $wingetZip -CompressionLevel Optimal -Force

    Write-Host '==> Writing SHA256SUMS.txt ...'
    $sums = @(Get-ChildItem -LiteralPath $OutDir -File | Where-Object { $_.Extension -eq '.zip' } | Sort-Object Name | ForEach-Object {
        "$((Get-FileHash -LiteralPath $_.FullName -Algorithm SHA256).Hash.ToLowerInvariant())  $($_.Name)"
    })
    Write-Utf8NoBom -Path (Join-Path $OutDir 'SHA256SUMS.txt') -Text (($sums -join "`n") + "`n")
} finally {
    Remove-Item Env:GOOS, Env:GOARCH, Env:CGO_ENABLED -ErrorAction SilentlyContinue
    Pop-Location
    if (Test-Path -LiteralPath $buildRoot) { Remove-Item -LiteralPath $buildRoot -Recurse -Force -ErrorAction SilentlyContinue }
}

Write-Host ''
Write-Host "Release artifacts for wopen $ver in ${OutDir}:"
Get-ChildItem -LiteralPath $OutDir -File | Sort-Object Name | ForEach-Object {
    Write-Host ("  {0,-44} {1,10:N0} bytes" -f $_.Name, $_.Length)
}
