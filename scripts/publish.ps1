<#
.SYNOPSIS
    Build wopen release artifacts locally and publish them to GitHub Releases.

.DESCRIPTION
    The local equivalent of .github/workflows/release.yml for when GitHub
    Actions is unavailable (for example on a private repository with no
    minutes left). It:

      1. checks git / gh / clean working tree / configured GitHub remote;
      2. runs scripts/package.ps1 (vet, test, cross-build amd64 + arm64,
         render Scoop + WinGet manifests, write SHA256SUMS.txt);
      3. verifies the artifacts (checksums, Scoop manifest version, the
         version reported by the built open.exe);
      4. creates the annotated tag v<version> if needed and pushes it;
      5. creates the GitHub Release with gh and attaches every file from
         dist\release.

    Requirements: git, GitHub CLI (gh) authenticated via "gh auth login",
    and a GitHub remote (default: origin).

.PARAMETER Version
    Release version, with or without a leading "v" (for example 1.0.0 or v1.0.0).

.PARAMETER Draft
    Create the release as a draft.

.PARAMETER Prerelease
    Mark the release as a prerelease.

.PARAMETER SkipTests
    Passed to scripts/package.ps1 (skips go vet / go test).

.PARAMETER SkipBuild
    Reuse the existing artifacts in dist\release instead of rebuilding.
    Useful for retrying a failed upload after the tag was already pushed.

.PARAMETER NotesFile
    Markdown file with release notes. Default: GitHub auto-generated notes.

.PARAMETER AllowDirty
    Allow publishing with uncommitted changes in the working tree. The tag
    still points at HEAD, so the binaries would contain edits that are not
    in the tagged commit; a warning is printed.

.PARAMETER DryRun
    Build and verify everything, then stop before tagging or publishing.

.PARAMETER Remote
    Git remote to push the tag to. Default: origin

.EXAMPLE
    ./scripts/publish.ps1 -Version 1.0.0

.EXAMPLE
    ./scripts/publish.ps1 -Version 1.0.0 -Draft

.EXAMPLE
    ./scripts/publish.ps1 -Version 1.0.0 -DryRun
#>
[CmdletBinding()]
param(
    [Parameter(Mandatory = $true)][string]$Version,
    [switch]$Draft,
    [switch]$Prerelease,
    [switch]$SkipTests,
    [switch]$SkipBuild,
    [string]$NotesFile = '',
    [switch]$AllowDirty,
    [switch]$DryRun,
    [string]$Remote = 'origin'
)

Set-StrictMode -Version Latest
$ErrorActionPreference = 'Stop'

$ver = $Version.Trim().TrimStart('v', 'V')
if ($ver -notmatch '^\d+\.\d+\.\d+([\-+][0-9A-Za-z.\-]+)?$') {
    throw "Invalid version '$Version'. Expected something like 1.0.0 or v1.0.0."
}
$tag        = "v$ver"
$Root       = Split-Path -Parent $PSScriptRoot
$releaseDir = Join-Path $Root 'dist\release'

function Require-Command {
    param([string]$Name, [string]$Hint)
    if (-not (Get-Command $Name -ErrorAction SilentlyContinue)) {
        throw "'$Name' was not found in PATH. $Hint"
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

Require-Command -Name git -Hint 'Install Git for Windows and make sure git is on PATH.'
Require-Command -Name gh  -Hint 'Install GitHub CLI (https://cli.github.com/), run "gh auth login", and make sure gh is on PATH.'

Push-Location $Root
try {
    # -----------------------------------------------------------------------
    # Prerequisites
    # -----------------------------------------------------------------------
    & git rev-parse --is-inside-work-tree *> $null
    if ($LASTEXITCODE -ne 0) {
        throw ("This directory is not a git repository. Create the repository and push it once, then re-run:`n" +
               "  git init -b main`n" +
               "  git add .`n" +
               "  git commit -m `"Initial commit`"`n" +
               "  gh repo create AndySze/wopen --public --source . --remote origin --push`n" +
               "  ./scripts/publish.ps1 -Version $ver")
    }

    & git remote get-url $Remote *> $null
    if ($LASTEXITCODE -ne 0) {
        throw ("Git remote '$Remote' is not configured. Create the GitHub repository and add the remote first:`n" +
               "  gh repo create AndySze/wopen --public --source . --remote origin --push")
    }

    & gh auth status *> $null
    if ($LASTEXITCODE -ne 0) {
        throw 'GitHub CLI is not authenticated. Run "gh auth login" first.'
    }

    $status = @(& git status --porcelain)
    if ($status.Count -gt 0) {
        if (-not $AllowDirty) {
            throw ("The working tree has uncommitted changes. Commit them first so the release matches the tagged commit`n" +
                   "(or pass -AllowDirty to publish anyway; the tag will point at HEAD while the binaries include your local edits):`n" +
                   ($status -join "`n"))
        }
        Write-Warning 'Working tree is dirty (-AllowDirty): the binaries include uncommitted changes, but the tag points at the last commit.'
    }

    # Friendly warning when the default source versions were not bumped.
    $installText = Get-Content -LiteralPath (Join-Path $Root 'install.ps1') -Raw
    if ($installText -match '\$BuildVersion\s*=\s*''([^'']+)''' -and $Matches[1] -ne $ver) {
        Write-Warning "install.ps1 `$BuildVersion is '$($Matches[1])' but this release is $ver. Source-checkout installs would still report the old version; consider bumping it before tagging."
    }
    $mainText = Get-Content -LiteralPath (Join-Path $Root 'cmd\open\main.go') -Raw
    if ($mainText -match 'var version = "([^"]+)"' -and $Matches[1] -ne $ver) {
        Write-Warning "cmd/open/main.go version is '$($Matches[1])' but this release is $ver. Source builds would still report the old version; consider bumping it before tagging."
    }

    # -----------------------------------------------------------------------
    # Build (or reuse) the release artifacts
    # -----------------------------------------------------------------------
    if ($SkipBuild) {
        Write-Host "==> Reusing existing artifacts in $releaseDir (-SkipBuild)"
    } else {
        $packageArgs = @{ Version = $ver }
        if ($SkipTests) { $packageArgs['SkipTests'] = $true }
        & (Join-Path $PSScriptRoot 'package.ps1') @packageArgs
    }

    # -----------------------------------------------------------------------
    # Verify artifacts before anything leaves the machine
    # -----------------------------------------------------------------------
    $required = @(
        'SHA256SUMS.txt',
        'wopen.json',
        "wopen_${ver}_winget-manifests.zip",
        "wopen_${ver}_windows_amd64.zip",
        "wopen_${ver}_windows_arm64.zip",
        'wopen_windows_amd64.zip',
        'wopen_windows_arm64.zip'
    )
    foreach ($name in $required) {
        $p = Join-Path $releaseDir $name
        if (-not (Test-Path -LiteralPath $p -PathType Leaf)) {
            throw "Missing release artifact: $p`nRun without -SkipBuild (or run scripts/package.ps1 -Version $ver first)."
        }
    }

    $sumsPath = Join-Path $releaseDir 'SHA256SUMS.txt'
    $sumCount = 0
    foreach ($line in @(Get-Content -LiteralPath $sumsPath)) {
        if ($line -match '^([0-9a-fA-F]{64})\s+\*?(\S.*?)\s*$') {
            $file = Join-Path $releaseDir $Matches[2]
            if (-not (Test-Path -LiteralPath $file -PathType Leaf)) {
                throw "SHA256SUMS.txt lists a missing file: $($Matches[2])"
            }
            if ((Get-Sha256Hex -Path $file) -ne $Matches[1].ToLowerInvariant()) {
                throw "Checksum mismatch for $($Matches[2]). Re-run without -SkipBuild."
            }
            $sumCount++
        }
    }
    if ($sumCount -eq 0) { throw 'SHA256SUMS.txt has no usable entries.' }

    $scoop = Get-Content -LiteralPath (Join-Path $releaseDir 'wopen.json') -Raw | ConvertFrom-Json
    if ($scoop.version -ne $ver) {
        throw "wopen.json is for version '$($scoop.version)', expected '$ver'. Re-run without -SkipBuild."
    }

    $smokeDir = Join-Path ([System.IO.Path]::GetTempPath()) ('wopen-smoke-' + [Guid]::NewGuid().ToString('N'))
    $oldLang = $env:WOPEN_LANG
    $versionOut = ''
    try {
        Add-Type -AssemblyName System.IO.Compression.FileSystem
        [System.IO.Compression.ZipFile]::ExtractToDirectory((Join-Path $releaseDir "wopen_${ver}_windows_amd64.zip"), $smokeDir)
        $smokeExe = Join-Path $smokeDir 'open.exe'
        if (-not (Test-Path -LiteralPath $smokeExe -PathType Leaf)) {
            throw 'open.exe is missing from the amd64 zip.'
        }
        $env:WOPEN_LANG = 'en'
        $versionOut = (& $smokeExe --version | Out-String).Trim()
    } finally {
        if ($null -eq $oldLang) {
            Remove-Item Env:WOPEN_LANG -ErrorAction SilentlyContinue
        } else {
            $env:WOPEN_LANG = $oldLang
        }
        if (Test-Path -LiteralPath $smokeDir) {
            Remove-Item -LiteralPath $smokeDir -Recurse -Force -ErrorAction SilentlyContinue
        }
    }
    if ($versionOut -ne "open $ver") {
        throw "Built binary reports '$versionOut', expected 'open $ver'. Re-run without -SkipBuild."
    }
    Write-Host "==> Verified $sumCount checksums and the amd64 binary ($versionOut)"

    $assets = @(Get-ChildItem -LiteralPath $releaseDir -File | Sort-Object Name | ForEach-Object { $_.FullName })
    if ($DryRun) {
        Write-Host ''
        Write-Host "Dry run complete: nothing was tagged or published. Tag $tag would be pushed to '$Remote' with these assets:"
        foreach ($a in $assets) { Write-Host "  $(Split-Path -Leaf $a)" }
        return
    }

    # -----------------------------------------------------------------------
    # Tag, push, release
    # -----------------------------------------------------------------------
    & git rev-parse -q --verify "refs/tags/$tag" *> $null
    if ($LASTEXITCODE -eq 0) {
        $tagCommit  = (& git rev-list -n 1 $tag | Out-String).Trim()
        $headCommit = (& git rev-parse HEAD | Out-String).Trim()
        if ($tagCommit -ne $headCommit) {
            throw "Tag $tag already exists at commit $tagCommit, not HEAD ($headCommit). Check out that commit or delete the tag (git tag -d $tag) before publishing."
        }
        Write-Host "==> Tag $tag already exists at HEAD"
    } else {
        & git tag -a $tag -m "wopen $tag"
        if ($LASTEXITCODE -ne 0) { throw "git tag failed (exit code $LASTEXITCODE)." }
        Write-Host "==> Created tag $tag"
    }

    # Never overwrite an existing GitHub Release.
    & gh release view $tag *> $null
    if ($LASTEXITCODE -eq 0) {
        throw "GitHub Release $tag already exists. Delete it first (gh release delete $tag --yes) or publish a new version."
    }

    Write-Host "==> Pushing tag $tag to $Remote ..."
    & git push $Remote "refs/tags/${tag}:refs/tags/${tag}"
    if ($LASTEXITCODE -ne 0) { throw "git push failed (exit code $LASTEXITCODE)." }

    $ghArgs = @('release', 'create', $tag) + $assets + @('--title', "wopen $tag", '--verify-tag')
    if ($Draft) { $ghArgs += '--draft' }
    if ($Prerelease) { $ghArgs += '--prerelease' }
    if ($NotesFile -ne '') {
        if (-not (Test-Path -LiteralPath $NotesFile -PathType Leaf)) { throw "Notes file not found: $NotesFile" }
        $ghArgs += @('--notes-file', (Resolve-Path -LiteralPath $NotesFile).Path)
    } else {
        $ghArgs += '--generate-notes'
    }

    Write-Host "==> Creating GitHub Release $tag ..."
    & gh @ghArgs
    if ($LASTEXITCODE -ne 0) {
        throw "gh release create failed (exit code $LASTEXITCODE). Tag $tag has been pushed; fix the problem and re-run with -SkipBuild to retry without rebuilding."
    }

    $releaseUrl = (& gh release view $tag --json url --jq .url 2>$null | Out-String).Trim()
    Write-Host ''
    Write-Host "Published wopen $tag"
    if ($releaseUrl -ne '') { Write-Host "Release: $releaseUrl" }
    Write-Host "One-line install (PowerShell): irm https://raw.githubusercontent.com/AndySze/wopen/main/install.ps1 | iex"
} finally {
    Pop-Location
}
