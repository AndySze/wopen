# wopen

**A macOS-style `open` command for Windows.** Open files, folders, and URLs from any terminal with one short command, using the apps Windows already has.

[English](README.md) | [简体中文](README.zh-CN.md)

![Platform](https://img.shields.io/badge/platform-Windows%2010%20%7C%2011-0078D6?logo=windows&logoColor=white)
![Go](https://img.shields.io/badge/Go-1.22%2B-00ADD8?logo=go&logoColor=white)
![License](https://img.shields.io/badge/license-MIT-green)

```powershell
open .                     # current folder in File Explorer
open baidu.com             # https://baidu.com in the default browser
open test.pdf              # default PDF reader
open test.jpg              # default image viewer
open "my file.docx"        # spaces in names are fine
open -R test.pdf           # reveal and select it in File Explorer
open -a msedge baidu.com   # open with a specific app
```

The repository is called **wopen** (Windows + open); the installed command is simply `open`.

## Why another opener?

Windows already has ways to open things, but each one only fits one shell or one kind of target:

- `start` is a `cmd.exe` builtin, and quoting is famously awkward: `start "my file.txt"` treats the quoted argument as the window title.
- `Invoke-Item` / `ii` only exist in PowerShell.
- `explorer .` only handles folders and always exits with a non-zero status.
- `wslview`, `winopen`, and friends solve the WSL-to-Windows case and do not run natively on Windows.
- `open` (npm) is cross-platform but needs Node.js.

`wopen` gives you one native, dependency-free `open.exe` that behaves the same in PowerShell, cmd, and Git Bash, and understands folders, files, and URLs in a single command.

## Features

- **One command for everything**: folders go to File Explorer, files to their associated program, URLs to the default browser.
- **Smart URL completion**: `baidu.com`, `www.example.com/path`, `localhost:3000`, `127.0.0.1:8080/api`, `[::1]:8080`, and `printer.local` are recognised and given the right scheme. Existing local files always win over URL detection.
- **Pick the app**: `-a chrome`, `-a msedge`, `-a notepad`, or a full path. Registered applications are found through the Windows `App Paths` registry, so they do not need to be on `PATH`.
- **macOS-style flags**: `-e` (Notepad), `-R` (reveal in Explorer), `-b` (background), `-u` (force URL), `-a` (application).
- **Multiple targets**: `open a.pdf b.jpg c.mp4` opens them in order. One bad target does not stop the rest.
- **Safe by construction**: launches go straight to `ShellExecuteW` and never through `cmd.exe`, so spaces, `&`, and quotes in paths or URLs are passed literally.
- **Preview mode**: `open --dry-run ...` prints exactly what would be launched.
- **Readable in every console**: help and error messages follow the Windows display language (English or Chinese); set `WOPEN_LANG=en` or `WOPEN_LANG=zh` to override.
- **One-line install**: installs from a GitHub Release with checksum verification, registers `PATH`, and needs no Go toolchain.

## Requirements

- Windows 10 or Windows 11 (x64 or Arm64).
- Nothing else for the one-line installer or a release zip.
- [Go](https://go.dev/dl/) 1.22 or newer only if you want to build from source.

## Installation

### One line (recommended)

In PowerShell:

```powershell
irm https://raw.githubusercontent.com/AndySze/wopen/main/install.ps1 | iex
```

In cmd.exe:

```bat
powershell -NoProfile -ExecutionPolicy Bypass -Command "irm https://raw.githubusercontent.com/AndySze/wopen/main/install.ps1 | iex"
```

The script downloads the latest release zip for your CPU architecture (amd64 or arm64) from GitHub Releases, verifies its SHA-256 against `SHA256SUMS.txt`, copies `open.exe` to `%USERPROFILE%\.local\bin\open.exe`, appends that directory to your **user** `PATH` if it is not already there (without touching existing entries), broadcasts the environment change, and checks the result with `open --version`.

The installer is plain text in this repository ([`install.ps1`](install.ps1)); read it first if you prefer. To pin a specific release version:

```powershell
$script = irm https://raw.githubusercontent.com/AndySze/wopen/main/install.ps1
& ([scriptblock]::Create($script)) -Version 1.0.0
```

Open a new terminal (PowerShell, cmd, or Git Bash) and `open` is ready. Terminals that are already running keep their old `PATH`.

### From a source checkout

```powershell
.\install.cmd
```

```powershell
powershell -ExecutionPolicy Bypass -File .\install.ps1
```

Inside a checkout the script builds `open.exe` with Go (or uses `dist\open.exe` when `-SkipBuild` is given or Go is missing) and installs it the same way. Pass `-FromRelease` (or any release option such as `-Version`) to download a published release instead of building. Running `.\install.ps1` directly inside the current PowerShell session also updates that session's `PATH`.

### Manual download

Every [release](https://github.com/AndySze/wopen/releases) contains:

| Asset | Purpose |
| --- | --- |
| `wopen_<version>_windows_amd64.zip` | `open.exe` + README + LICENSE for x64 Windows |
| `wopen_<version>_windows_arm64.zip` | The same for Windows on Arm |
| `wopen_windows_amd64.zip`, `wopen_windows_arm64.zip` | Identical copies under stable names, used by the one-line installer (`releases/latest/download/...`) |
| `SHA256SUMS.txt` | SHA-256 of every zip |
| `wopen.json` | Scoop manifest for this release |
| `wopen_<version>_winget-manifests.zip` | WinGet manifests ready for submission |

Unzip `open.exe` into any directory on your `PATH`, or save it as `dist\open.exe` next to `install.ps1` and run `.\install.cmd -SkipBuild`.

### Installer options

| Option | Description |
| --- | --- |
| `-InstallDir <dir>` | Install directory. Default: `%USERPROFILE%\.local\bin` |
| `-Version <ver>` | Download this release (for example `1.0.0`). Implies release mode. Default: latest |
| `-FromRelease` | Download a release instead of building, even inside a checkout |
| `-Repo <owner/name>` | Download releases from another GitHub repository (forks). Default: `AndySze/wopen` |
| `-DownloadBaseUrl <url>` | Base URL hosting `latest/download` and `download/v<version>` assets, for mirrors or tests. Default: `https://github.com/<Repo>/releases` |
| `-SkipBuild` | Checkout only: install `dist\open.exe` instead of running `go build` |
| `-NoPathUpdate` | Copy the binary but do not modify the user `PATH` |
| `-Uninstall` | Remove the tool |

### Uninstall

From a checkout:

```powershell
.\install.cmd -Uninstall
```

Without a clone:

```powershell
$script = irm https://raw.githubusercontent.com/AndySze/wopen/main/install.ps1
& ([scriptblock]::Create($script)) -Uninstall
```

This removes `open.exe`. If the install directory still contains other files (for example other tools in `~\.local\bin`), the directory and its `PATH` entry are kept; otherwise both are cleaned up.

### Package managers

Manifests for the two main Windows package managers are generated for every release:

- **Scoop** — `wopen.json` is attached to each release. Install it directly, no bucket required:

  ```powershell
  scoop install https://github.com/AndySze/wopen/releases/latest/download/wopen.json
  ```

  Its `bin` entry is `open.exe`, so Scoop exposes the `open` command. URL-installed manifests are not auto-updated; run the command again to move to the newest release. Bucket maintainers can copy the release's `wopen.json` into `bucket\wopen.json` (the manifest includes `checkver`).

- **WinGet** — `wopen_<version>_winget-manifests.zip` contains the `AndySze.wopen` manifests (x64 and arm64, `zip` + nested `portable` installer with command alias `open`). Once the first submission to [microsoft/winget-pkgs](https://github.com/microsoft/winget-pkgs) is accepted, install with:

  ```powershell
  winget install --id AndySze.wopen -e
  ```

  To try the generated manifests before they are published, unzip the archive and run `winget install --manifest manifests\a\AndySze\wopen\<version>`.

### Alternative: `go install`

```powershell
go install github.com/AndySze/wopen/cmd/open@latest
```

This places `open.exe` in `%USERPROFILE%\go\bin`, which must be on your `PATH`. From a local checkout, `go install ./cmd/open` does the same.

## Usage

```
open [options] <target> [<target> ...]
open [options] -a <app> [<target> ...]
```

### Options

| Option | Description |
| --- | --- |
| `-a, --app <app>` | Open with the given application: an executable name, a full path, or a registered app name (`chrome`, `msedge`, `notepad`, `explorer`, `wps`, ...). Without targets, just launch the app. |
| `-e, --edit` | Open files in Notepad. |
| `-R, --reveal` | Reveal and select the file or directory in File Explorer. |
| `-b, --background` | Open in the background without bringing the window to the foreground (best effort; see Limitations). |
| `-u, --url` | Treat every target as a URL, adding a scheme when missing. |
| `--dry-run` | Print what would be done without opening anything. |
| `-h, --help` | Show help (`/?` is accepted as well). |
| `-v, --version` | Show the version. |

Flags may appear before or after targets. `--` ends option parsing, short flags can be clustered (`-Rb`), and `-a` accepts `-a App`, `-aApp`, `-a=App`, and `--app=App`.

### Examples

```powershell
open .                                     # current directory
open ..                                    # parent directory
open D:\work\docs                          # a specific directory
open baidu.com                             # https://baidu.com
open www.baidu.com/s?wd=golang             # https://www.baidu.com/s?wd=golang
open https://example.com/a?b=1&c=2         # URLs with a scheme are used as-is
open localhost:3000                        # http://localhost:3000
open 127.0.0.1:8080/api                    # http://127.0.0.1:8080/api
open test.pdf                              # default PDF reader
open test.jpg                              # default image viewer
open "my file.docx"                        # file name with spaces
open a.pdf b.jpg c.mp4                     # several targets, in order
open -a notepad test.txt                   # open with Notepad
open -a msedge baidu.com                   # open a URL in Microsoft Edge
open -a "C:\Program Files\App\app.exe" .   # app given by full path
open -a msedge                             # just launch Edge
open -e notes.txt                          # edit in Notepad
open -R test.pdf                           # reveal in File Explorer
open -b report.pdf                         # open in the background
open -u test.pdf                           # force URL: https://test.pdf
open --dry-run test.pdf                    # preview only
```

Example dry run:

```
> open --dry-run . baidu.com test.pdf
[dry-run] open directory "D:\work"
[dry-run] open https://baidu.com in default browser
[dry-run] open "D:\work\test.pdf" with default program
```

### How URLs are recognised

1. **Existing local paths win.** If a file named `baidu.com` exists in the current directory, `open baidu.com` opens that file. Use `-u` to force URL handling.
2. Addresses with `://` (`http`, `https`, `ftp`, `file`, ...) and known opaque schemes such as `mailto:` and `ms-settings:` are passed through unchanged.
3. Scheme-less domains are completed with `https://` when the top-level domain is in a curated allow-list (`baidu.com`, `github.io`, `my-site.dev`, `中文.com`, ...). Hosts starting with `www.` are trusted even if their TLD is not listed.
4. `localhost`, IPv4 literals, `[IPv6]` literals, and `.local` mDNS names are completed with `http://`.
5. Suffixes that collide with common file extensions (`.md`, `.sh`, `.py`, `.rs`, `.cc`, `.pl`, `.pro`, `.zip`, `.mov`, `.one`, `.run`, `.pub`, ...) are deliberately **not** treated as domains, so a mistyped `open README.md` reports "no such file or directory" instead of quietly opening a web site.
6. Anything else is an error. Use `-u` when you really mean a URL.

### Exit codes

| Code | Meaning |
| --- | --- |
| `0` | Everything succeeded. |
| `1` | At least one target could not be opened. Other valid targets are still opened. |
| `2` | Usage or option error (unknown option, conflicting options, missing target). |

### Language

CLI messages are English by default and switch to Chinese automatically when the Windows display language is Chinese. Override with the `WOPEN_LANG` environment variable:

```powershell
$env:WOPEN_LANG = "en"    # force English
$env:WOPEN_LANG = "zh"    # force Chinese
```

## How it works

- **Default open** calls `ShellExecuteW(NULL, "open", target, ...)` and lets Windows choose the handler: Explorer for folders, the associated program for files, and the registered protocol handler (normally the default browser) for URLs. COM is initialised as STA first because some shell extensions rely on it. Nothing is routed through `cmd.exe`, so there is no command-injection surface.
- **`-R`** starts `explorer.exe /select,"<path>"` with a verbatim command line, avoiding `explorer`'s own quoting quirks.
- **`-a` resolution order**: explicit path (absolute, relative, or a file in the current directory) → `App Paths` registry keys (`HKCU`, `HKLM`, `HKLM\WOW6432Node`, trying `name` and `name.exe`) → `PATH`. Registry entries that point to missing files are skipped. `%VAR%`, `$VAR`, and `~` are expanded.
- **Planning and execution are separate.** Every invocation is first turned into a small list of actions (`actShell` / `actReveal`), which is what `--dry-run` prints and what the tests inspect.
- **Console output** uses `WriteConsoleW` when stdout/stderr is a real console handle, so Chinese text is readable even in a legacy GBK `cmd.exe`; pipes and redirected output receive UTF-8.

## Releasing

Releases are built by GitHub Actions:

1. `scripts/package.ps1 -Version vX.Y.Z` runs `go vet` and `go test`, cross-compiles `open.exe` for `windows/amd64` and `windows/arm64` with the version injected through `-ldflags`, zips the binaries with the docs, renders the Scoop and WinGet manifests from `packaging/`, and writes `SHA256SUMS.txt`.
2. Pushing a tag such as `v1.0.0` triggers [`.github/workflows/release.yml`](.github/workflows/release.yml), which runs that script and publishes everything to a GitHub Release.
3. The one-line installer always pulls from `releases/latest/download/...`, so it picks up the new release without any change.

To cut a release with GitHub Actions:

```powershell
# keep the default version in cmd/open/main.go and $BuildVersion in install.ps1 in sync, then:
git tag v1.0.0
git push origin v1.0.0
```

You can dry-run the whole pipeline locally with `./scripts/package.ps1 -Version v1.0.0` (output in `dist\release`).

### Publishing without GitHub Actions

Shipping a release does not depend on Actions minutes. GitHub Actions is free for public repositories, but if the workflow is unavailable (private repository with an exhausted quota, a spending limit, or a restricted account), build locally and upload the same assets with the GitHub CLI:

```powershell
# first time only: create the public repository and push main
git init -b main
git add .
git commit -m "Initial commit"
gh repo create AndySze/wopen --public --source . --remote origin --push

# every release: test, build, verify, tag, push, create the GitHub Release
./scripts/publish.ps1 -Version 1.0.0

./scripts/publish.ps1 -Version 1.0.0 -Draft    # draft release
./scripts/publish.ps1 -Version 1.0.0 -DryRun   # build + verify only; no tag, no push, no Release
```

`scripts/publish.ps1` requires `git`, an authenticated `gh` (`gh auth login`), a clean working tree, and a GitHub remote (`origin`). Before pushing anything it verifies every checksum, the Scoop manifest version, and the version reported by the built `open.exe`. It refuses to overwrite an existing tag or Release, and if uploading fails after the tag was pushed it tells you to re-run with `-SkipBuild` (no rebuild). Other flags: `-Draft`, `-Prerelease`, `-NotesFile notes.md`, `-SkipTests`, `-SkipBuild`, `-AllowDirty`, `-DryRun`, `-Remote <name>`.

Prefer doing it by hand? Run `./scripts/package.ps1 -Version 1.0.0`, create and push the tag `v1.0.0`, then either:

```powershell
$assets = (Get-ChildItem dist\release -File).FullName
gh release create v1.0.0 $assets --title "wopen v1.0.0" --generate-notes --verify-tag
```

or upload every file from `dist\release` in the GitHub web UI ("Draft a new release" → select tag `v1.0.0` → attach the assets). The one-line installer only needs the stable-named `wopen_windows_amd64.zip` / `wopen_windows_arm64.zip`, `SHA256SUMS.txt`, and `install.ps1` on `main`; the other files are for direct downloads and package managers.

## Project structure

```
wopen/
├─ .github/workflows/
│  ├─ ci.yml         vet, test, build on pushes and pull requests
│  └─ release.yml    tag v* -> tests, packages, GitHub Release
├─ cmd/open/
│  ├─ main.go        entry point, flow, help text (EN/ZH)
│  ├─ args.go        option parsing and validation
│  ├─ url.go         URL detection and completion
│  ├─ plan.go        target classification and action planning
│  ├─ win.go         ShellExecuteW, COM init, Explorer reveal, App Paths lookup
│  ├─ i18n.go        language detection (WOPEN_LANG / display language)
│  ├─ console.go     UTF-16 console output
│  └─ *_test.go      unit, real-launch, and end-to-end CLI tests
├─ packaging/
│  ├─ scoop/wopen.json                Scoop manifest template
│  └─ winget/AndySze.wopen*.yaml      WinGet manifest templates
├─ scripts/
│  ├─ package.ps1    test, cross-build, render manifests, write checksums
│  └─ publish.ps1    local build + verify + tag + push + GitHub Release via gh
├─ dist/                 local build output (git-ignored)
├─ install.ps1           one-line installer: builds from a checkout or downloads + verifies a release
├─ install.cmd           one-command entry point for checkouts
├─ README.md             English (default)
├─ README.zh-CN.md       Chinese
└─ LICENSE               MIT
```

## Development

```powershell
go test ./...                          # run all tests
go vet ./...
go build -o dist\open.exe ./cmd/open   # build a local binary
./scripts/package.ps1 -Version v1.0.0  # build all release artifacts locally
```

The test suite covers URL detection, argument parsing, action planning, app resolution, path/tilde/environment expansion, English and Chinese messages, a real `ShellExecuteW` launch of a windowless helper program (verifying argument passing without opening any GUI windows), and end-to-end `--dry-run` / exit-code checks against the compiled `open.exe`.

## Limitations

- Windows only.
- `-a` does not activate UWP apps through their protocol handlers; point it at an executable or pass a protocol URL instead.
- `-R` on a drive root (such as `D:\`) cannot select it in a parent folder, because there is none.
- `-b` is best effort: single-instance apps such as browsers and File Explorer decide for themselves whether to come to the foreground.
- Opening a file type with no registered association may show the Windows "How do you want to open this file?" dialog or fail with "no program is associated with this file type".
- macOS `open` flags not implemented: `-W` (wait), `-n` (new instance), `-t` (default text editor; `-e` uses Notepad), `--args`.
- Scoop manifests installed from a URL do not auto-update themselves; use a bucket or re-run the install command. WinGet installs depend on the first manifest submission being accepted upstream.

## License

[MIT](LICENSE)
