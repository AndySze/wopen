<#
.SYNOPSIS
    Install (or uninstall) the "open" command from wopen (https://github.com/AndySze/wopen).

.DESCRIPTION
    Works in two modes:

    * Source checkout: when this script sits next to cmd\open\main.go, it builds
      open.exe with the Go toolchain (or uses the prebuilt dist\open.exe),
      installs it into the install directory (default: %USERPROFILE%\.local\bin),
      adds that directory to the per-user PATH when needed, and broadcasts the
      environment change so new terminals pick it up.

    * Release download: when the script is run outside a checkout (for example
      via "irm https://raw.githubusercontent.com/AndySze/wopen/main/install.ps1 | iex")
      or with -FromRelease / -Version, it downloads the official zip for the
      current CPU architecture from GitHub Releases, verifies its SHA-256
      against SHA256SUMS.txt, and then installs it the same way.

.PARAMETER InstallDir
    Directory to install open.exe into. Default: %USERPROFILE%\.local\bin

.PARAMETER Version
    Release version to download (for example 1.0.0 or v1.0.0). Implies release
    mode. Default: latest release.

.PARAMETER FromRelease
    Always download a release instead of building from source, even inside a
    source checkout.

.PARAMETER Repo
    GitHub repository (owner/name) to download releases from.
    Default: AndySze/wopen

.PARAMETER DownloadBaseUrl
    Base URL that hosts "latest/download" and "download/v<version>" assets.
    Default: https://github.com/<Repo>/releases  (override for mirrors or tests)

.PARAMETER Uninstall
    Remove open.exe (and the install directory + PATH entry when nothing else
    is left in it).

.PARAMETER SkipBuild
    Source mode only: do not run "go build"; install the prebuilt dist\open.exe.

.PARAMETER NoPathUpdate
    Install the binary but do not modify the per-user PATH.

.EXAMPLE
    irm https://raw.githubusercontent.com/AndySze/wopen/main/install.ps1 | iex

.EXAMPLE
    powershell -ExecutionPolicy Bypass -File .\install.ps1

.EXAMPLE
    .\install.ps1 -InstallDir D:\tools\bin

.EXAMPLE
    .\install.ps1 -Uninstall
#>
[CmdletBinding()]
param(
    [string]$InstallDir = (Join-Path $env:USERPROFILE '.local\bin'),
    [string]$Version = '',
    [switch]$FromRelease,
    [string]$Repo = 'AndySze/wopen',
    [string]$DownloadBaseUrl = '',
    [switch]$Uninstall,
    [switch]$SkipBuild,
    [switch]$NoPathUpdate
)

Set-StrictMode -Version Latest
$ErrorActionPreference = 'Stop'

$BuildVersion = '1.0.0'
$ExeName      = 'open.exe'
$Root         = ''
if ($PSScriptRoot) {
    $Root = $PSScriptRoot
} else {
    # When the script is piped into Invoke-Expression there is no script file;
    # $MyInvocation.MyCommand may be a scriptblock without a Path property.
    $commandPath = $null
    try { $commandPath = $MyInvocation.MyCommand.Path } catch { $commandPath = $null }
    if ($commandPath) { $Root = Split-Path -Parent $commandPath }
}
$InstallDir = [System.IO.Path]::GetFullPath($InstallDir)
$TargetExe  = Join-Path $InstallDir $ExeName

# ---------------------------------------------------------------------------
# Small .NET helpers (no module dependencies, so they also work when
# PowerShell 5.1 is started from a PowerShell 7 session with a custom
# PSModulePath, and in ConstrainedLanguage-friendly scenarios)
# ---------------------------------------------------------------------------

function Save-Url {
    param([string]$Uri, [string]$OutFile)
    try {
        [System.Net.ServicePointManager]::SecurityProtocol = [System.Net.ServicePointManager]::SecurityProtocol -bor [System.Net.SecurityProtocolType]::Tls12
    } catch { }
    $client = New-Object System.Net.WebClient
    try {
        $client.DownloadFile($Uri, $OutFile)
    } finally {
        $client.Dispose()
    }
}

function Get-Sha256Hex {
    param([string]$Path)
    $sha = [System.Security.Cryptography.SHA256]::Create()
    try {
        $stream = [System.IO.File]::OpenRead($Path)
        try {
            $bytes = $sha.ComputeHash($stream)
        } finally {
            $stream.Dispose()
        }
    } finally {
        $sha.Dispose()
    }
    return ([System.BitConverter]::ToString($bytes) -replace '-', '').ToLowerInvariant()
}

function Expand-Zip {
    param([string]$ZipPath, [string]$Destination)
    Add-Type -AssemblyName System.IO.Compression.FileSystem
    [System.IO.Compression.ZipFile]::ExtractToDirectory($ZipPath, $Destination)
}

# ---------------------------------------------------------------------------
# PATH helpers
# ---------------------------------------------------------------------------

function Normalize-PathEntry {
    param([string]$Entry)
    if ($null -eq $Entry) { return '' }
    $p = $Entry.Trim().Trim('"')
    if ($p -eq '') { return '' }
    try { $p = [Environment]::ExpandEnvironmentVariables($p) } catch { }
    $p = $p -replace '/', '\'
    $p = $p.TrimEnd('\')
    if ($p -match '^[A-Za-z]:$') { $p = $p + '\' }
    return $p.ToLowerInvariant()
}

function Get-UserPathEntries {
    $raw = [Environment]::GetEnvironmentVariable('Path', 'User')
    if ([string]::IsNullOrWhiteSpace($raw)) { return @() }
    return @($raw -split ';' | Where-Object { $_.Trim() -ne '' })
}

function Test-UserPathContains {
    param([string]$Dir)
    $want = Normalize-PathEntry $Dir
    foreach ($entry in @(Get-UserPathEntries)) {
        if ((Normalize-PathEntry $entry) -eq $want) { return $true }
    }
    return $false
}

function Add-UserPathEntry {
    param([string]$Dir)
    if (Test-UserPathContains $Dir) { return $false }
    $entries = @(Get-UserPathEntries) + $Dir
    [Environment]::SetEnvironmentVariable('Path', ($entries -join ';'), 'User')
    return $true
}

function Remove-UserPathEntry {
    param([string]$Dir)
    $want   = Normalize-PathEntry $Dir
    $before = @(Get-UserPathEntries)
    $after  = @($before | Where-Object { (Normalize-PathEntry $_) -ne $want })
    if ($after.Count -eq $before.Count) { return $false }
    $newValue = $null
    if ($after.Count -gt 0) { $newValue = $after -join ';' }
    [Environment]::SetEnvironmentVariable('Path', $newValue, 'User')
    return $true
}

function Sync-ProcessPath {
    param([string]$Dir, [bool]$Add)
    $want  = Normalize-PathEntry $Dir
    $parts = @($env:Path -split ';' | Where-Object { $_.Trim() -ne '' })
    $has   = $false
    foreach ($p in $parts) {
        if ((Normalize-PathEntry $p) -eq $want) { $has = $true; break }
    }
    if ($Add -and -not $has) {
        $env:Path = (@($parts) + $Dir) -join ';'
    } elseif (-not $Add -and $has) {
        $kept = @($parts | Where-Object { (Normalize-PathEntry $_) -ne $want })
        $env:Path = $kept -join ';'
    }
}

function Send-EnvironmentChanged {
    # Tell Explorer and other long-running processes that the environment
    # changed, so newly opened terminals inherit the updated PATH.
    try {
        if (-not ('QuickOpenNativeMethods' -as [type])) {
            Add-Type -TypeDefinition @'
using System;
using System.Runtime.InteropServices;

public static class QuickOpenNativeMethods
{
    [DllImport("user32.dll", SetLastError = true, CharSet = CharSet.Unicode)]
    public static extern IntPtr SendMessageTimeout(
        IntPtr hWnd, uint Msg, UIntPtr wParam, string lParam,
        uint fuFlags, uint uTimeout, out UIntPtr lpdwResult);
}
'@
        }
        $result = [UIntPtr]::Zero
        [void][QuickOpenNativeMethods]::SendMessageTimeout(
            [IntPtr]0xffff, 0x001A, [UIntPtr]::Zero, 'Environment', 2, 5000, [ref]$result)
    } catch {
        Write-Warning "Could not broadcast the environment change: $($_.Exception.Message)"
    }
}

function Find-ShadowingOpen {
    # Returns the first open.* found on PATH if it is NOT our installed copy.
    $want = Normalize-PathEntry $TargetExe
    foreach ($entry in @($env:Path -split ';')) {
        $dir = $entry.Trim().Trim('"')
        if ($dir -eq '') { continue }
        foreach ($ext in @('.exe', '.cmd', '.bat', '.com')) {
            $candidate = Join-Path $dir ('open' + $ext)
            if (Test-Path -LiteralPath $candidate -PathType Leaf) {
                if ((Normalize-PathEntry $candidate) -ne $want) { return $candidate }
                return $null
            }
        }
    }
    return $null
}

# ---------------------------------------------------------------------------
# Source mode
# ---------------------------------------------------------------------------

function Build-Open {
    param([string]$WorkDir)
    $outExe = Join-Path $WorkDir $ExeName
    $go = Get-Command go -ErrorAction SilentlyContinue
    if (-not $SkipBuild -and $go) {
        Write-Host "Building $ExeName $BuildVersion from source with $($go.Source) ..."
        Push-Location $Root
        try {
            & $go.Source build -trimpath -ldflags "-s -w -X main.version=$BuildVersion" -o $outExe ./cmd/open
            $buildExit = $LASTEXITCODE
        } finally {
            Pop-Location
        }
        if ($buildExit -ne 0 -or -not (Test-Path -LiteralPath $outExe)) {
            throw "go build failed (exit code $buildExit)."
        }
        return $outExe
    }

    $prebuilt = Join-Path $Root 'dist\open.exe'
    if (Test-Path -LiteralPath $prebuilt) {
        Write-Host "Using prebuilt $prebuilt"
        Copy-Item -LiteralPath $prebuilt -Destination $outExe -Force
        return $outExe
    }
    throw "Go toolchain not found and dist\open.exe is missing. Install Go (https://go.dev/dl/) and re-run, or use -FromRelease to download a published release."
}

# ---------------------------------------------------------------------------
# Release mode
# ---------------------------------------------------------------------------

function Get-TargetArch {
    $arch = $env:PROCESSOR_ARCHITECTURE
    if ($arch -eq 'x86' -and $env:PROCESSOR_ARCHITEW6432) { $arch = $env:PROCESSOR_ARCHITEW6432 }
    switch ($arch) {
        'AMD64' { return 'amd64' }
        'ARM64' { return 'arm64' }
        default { throw "Unsupported CPU architecture '$arch'. Prebuilt binaries exist for amd64 and arm64; build from source instead." }
    }
}

function Get-ReleaseExe {
    param([string]$WorkDir)

    $arch = Get-TargetArch
    $base = $DownloadBaseUrl.TrimEnd('/')
    $ver  = $Version.Trim().TrimStart('v', 'V')
    if ($ver -ne '') {
        if ($ver -notmatch '^\d+\.\d+\.\d+([\-+][0-9A-Za-z.\-]+)?$') {
            throw "Invalid -Version '$Version'. Expected a release version such as 1.0.0."
        }
        $prefix  = "$base/download/v$ver"
        $zipName = "wopen_${ver}_windows_${arch}.zip"
    } else {
        $prefix  = "$base/latest/download"
        $zipName = "wopen_windows_${arch}.zip"
    }

    $downloadDir = Join-Path $WorkDir 'download'
    New-Item -ItemType Directory -Force -Path $downloadDir | Out-Null
    $zipPath  = Join-Path $downloadDir $zipName
    $sumsPath = Join-Path $downloadDir 'SHA256SUMS.txt'

    Write-Host "Downloading $prefix/$zipName ..."
    try {
        Save-Url -Uri "$prefix/$zipName" -OutFile $zipPath
        Save-Url -Uri "$prefix/SHA256SUMS.txt" -OutFile $sumsPath
    } catch {
        throw "Download failed: $($_.Exception.Message)`nCheck your network connection and that release assets exist at $prefix."
    }

    $expected = $null
    foreach ($line in @(Get-Content -LiteralPath $sumsPath)) {
        if ($line -match '^([0-9a-fA-F]{64})\s+\*?(\S.*?)\s*$') {
            if ($Matches[2] -eq $zipName) { $expected = $Matches[1].ToLowerInvariant(); break }
        }
    }
    if (-not $expected) {
        throw "SHA256SUMS.txt has no entry for $zipName."
    }
    $actual = Get-Sha256Hex -Path $zipPath
    if ($actual -ne $expected) {
        throw "Checksum mismatch for $zipName (expected $expected, got $actual)."
    }
    Write-Host "Checksum verified ($zipName)."

    $extractDir = Join-Path $WorkDir 'extract'
    Expand-Zip -ZipPath $zipPath -Destination $extractDir
    $exe = Join-Path $extractDir $ExeName
    if (-not (Test-Path -LiteralPath $exe -PathType Leaf)) {
        throw "$ExeName was not found inside $zipName."
    }
    return $exe
}

# ---------------------------------------------------------------------------
# Uninstall
# ---------------------------------------------------------------------------

if ($Uninstall) {
    $removedExe = $false
    if (Test-Path -LiteralPath $TargetExe -PathType Leaf) {
        try {
            Remove-Item -LiteralPath $TargetExe -Force
        } catch {
            throw "Failed to remove $TargetExe. Close any running open.exe and re-run. ($($_.Exception.Message))"
        }
        $removedExe = $true
        Write-Host "Removed $TargetExe"
    } else {
        Write-Host "Nothing to remove: $TargetExe was not found."
    }

    $dirExists = Test-Path -LiteralPath $InstallDir -PathType Container
    $dirEmpty  = $false
    if ($dirExists) {
        $dirEmpty = -not (@(Get-ChildItem -LiteralPath $InstallDir -Force | Select-Object -First 1).Count -gt 0)
    }
    if ($dirEmpty) {
        Remove-Item -LiteralPath $InstallDir -Force
        Write-Host "Removed empty directory $InstallDir"
    }
    if (-not $dirExists -or $dirEmpty) {
        if (-not $NoPathUpdate) {
            if (Remove-UserPathEntry $InstallDir) {
                Send-EnvironmentChanged
                Write-Host "Removed $InstallDir from your user PATH."
            }
        }
    } elseif ($removedExe) {
        Write-Host "Kept $InstallDir and its PATH entry because the directory still contains other files."
    }
    Sync-ProcessPath -Dir $InstallDir -Add $false
    Write-Host "Uninstall complete."
    exit 0
}

# ---------------------------------------------------------------------------
# Decide between building from source and downloading a release
# ---------------------------------------------------------------------------

$hasSource = $false
if ($Root -ne '') {
    $hasSource = Test-Path -LiteralPath (Join-Path $Root 'cmd\open\main.go') -PathType Leaf
}
$customRepo     = ($Repo -ne 'AndySze/wopen')
$customDownload = ($DownloadBaseUrl -ne '')
if (-not $customDownload) {
    if ($Repo -notmatch '^[^/\s]+/[^/\s]+$') {
        throw "Invalid -Repo '$Repo'. Expected owner/name, for example AndySze/wopen."
    }
    $DownloadBaseUrl = "https://github.com/$Repo/releases"
}
# A checkout builds from source unless release mode is requested explicitly.
$useRelease = $FromRelease -or (-not $hasSource) -or ($Version -ne '') -or $customDownload -or $customRepo

# ---------------------------------------------------------------------------
# Install
# ---------------------------------------------------------------------------

$workDir = Join-Path ([System.IO.Path]::GetTempPath()) ('wopen-install-' + [Guid]::NewGuid().ToString('N'))
New-Item -ItemType Directory -Force -Path $workDir | Out-Null
try {
    if ($useRelease) {
        $sourceExe = Get-ReleaseExe -WorkDir $workDir
    } else {
        $sourceExe = Build-Open -WorkDir $workDir
    }
    if (-not (Test-Path -LiteralPath $InstallDir -PathType Container)) {
        New-Item -ItemType Directory -Force -Path $InstallDir | Out-Null
    }
    try {
        Copy-Item -LiteralPath $sourceExe -Destination $TargetExe -Force
    } catch {
        throw "Failed to copy to $TargetExe. Is another open.exe still running? Close it and re-run. ($($_.Exception.Message))"
    }
} finally {
    if (Test-Path -LiteralPath $workDir) {
        Remove-Item -LiteralPath $workDir -Recurse -Force -ErrorAction SilentlyContinue
    }
}

$pathAdded = $false
if (-not $NoPathUpdate) {
    $pathAdded = Add-UserPathEntry $InstallDir
    if ($pathAdded) { Send-EnvironmentChanged }
}
Sync-ProcessPath -Dir $InstallDir -Add $true

# Verify the installed binary actually runs.
$versionOutput = (& $TargetExe --version | Out-String).Trim()
if ($LASTEXITCODE -ne 0 -or -not $versionOutput) {
    throw "Installed binary failed to run: $TargetExe --version"
}

Write-Host ""
Write-Host "Installed: $TargetExe ($versionOutput)"
if ($NoPathUpdate) {
    Write-Host "PATH:      not modified (-NoPathUpdate was given)"
} elseif ($pathAdded) {
    Write-Host "PATH:      added $InstallDir to your user PATH (new terminals pick it up automatically)"
} else {
    Write-Host "PATH:      $InstallDir is already in your user PATH"
}

$shadow = Find-ShadowingOpen
if ($shadow) {
    Write-Warning "Another 'open' command appears earlier in PATH and will take precedence: $shadow"
}

Write-Host ""
Write-Host "Try it in a new terminal:"
Write-Host "  open ."
Write-Host "  open baidu.com"
Write-Host "  open --help"
