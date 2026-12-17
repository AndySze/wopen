# wopen

**Windows 下的类 macOS `open` 命令。** 在任意终端里用一条短命令打开文件、目录和网址，交给系统默认程序处理。

[English](README.md) | [简体中文](README.zh-CN.md)

![Platform](https://img.shields.io/badge/platform-Windows%2010%20%7C%2011-0078D6?logo=windows&logoColor=white)
![Go](https://img.shields.io/badge/Go-1.22%2B-00ADD8?logo=go&logoColor=white)
![License](https://img.shields.io/badge/license-MIT-green)

```powershell
open .                     # 资源管理器打开当前目录
open baidu.com             # 默认浏览器打开 https://baidu.com
open test.pdf              # 默认 PDF 阅读器打开
open test.jpg              # 默认图片查看器打开
open "my file.docx"        # 带空格的文件名也没问题
open -R test.pdf           # 在资源管理器中定位并选中 test.pdf
open -a msedge baidu.com   # 指定 Edge 打开
```

仓库名叫 **wopen**（Windows + open），安装后的命令仍然就叫 `open`。

## 为什么还要再做一个？

Windows 自带的打开方式不少，但每一种只适合某一种 shell 或某一类目标：

- `start` 是 `cmd.exe` 的内置命令，引号规则很坑：`start "my file.txt"` 会把带引号的参数当成窗口标题。
- `Invoke-Item` / `ii` 只在 PowerShell 里存在。
- `explorer .` 只能打开目录，而且永远返回非零退出码。
- `wslview`、`winopen` 等解决的是从 WSL 调 Windows 程序的场景，不能原生运行在 Windows 终端里。
- npm 上的 `open` 跨平台，但依赖 Node.js。

`wopen` 提供一个原生、零依赖的 `open.exe`：在 PowerShell、cmd、Git Bash 里行为一致，一条命令同时搞定目录、文件和网址。

## 特性

- **一条命令通吃**：目录交给资源管理器，文件交给默认关联程序，网址交给默认浏览器。
- **智能补全网址**：识别 `baidu.com`、`www.example.com/path`、`localhost:3000`、`127.0.0.1:8080/api`、`[::1]:8080`、`printer.local` 并补全正确协议；已存在的本地文件永远优先于网址识别。
- **指定应用**：`-a chrome`、`-a msedge`、`-a notepad` 或完整路径。已安装应用通过 Windows `App Paths` 注册表查找，不必在 `PATH` 里。
- **macOS 风格选项**：`-e`（记事本）、`-R`（资源管理器中定位）、`-b`（后台打开）、`-u`（强制按网址）、`-a`（指定应用）。
- **多目标**：`open a.pdf b.jpg c.mp4` 依次打开；某个目标失败不影响其余目标。
- **安全**：直接调用 `ShellExecuteW`，不经过 `cmd.exe`，路径和网址里的空格、`&`、引号按字面传递。
- **预演模式**：`open --dry-run ...` 只打印将要执行的操作。
- **各种控制台都不乱码**：提示跟随 Windows 显示语言（中文系统中文提示，其它英文），可用 `WOPEN_LANG=en` 或 `WOPEN_LANG=zh` 强制切换。
- **一行命令安装**：从 GitHub Release 下载并校验 SHA-256，自动注册 `PATH`，不需要 Go 工具链。

## 环境要求

- Windows 10 或 Windows 11（x64 或 Arm64）。
- 使用一行安装脚本或 Release 压缩包不需要其它依赖。
- 仅在从源码构建时需要 [Go](https://go.dev/dl/) 1.22 及以上。

## 安装

### 一行命令（推荐）

PowerShell：

```powershell
irm https://raw.githubusercontent.com/AndySze/wopen/main/install.ps1 | iex
```

cmd.exe：

```bat
powershell -NoProfile -ExecutionPolicy Bypass -Command "irm https://raw.githubusercontent.com/AndySze/wopen/main/install.ps1 | iex"
```

脚本会按当前 CPU 架构（amd64 或 arm64）从 GitHub Releases 下载最新版压缩包，对照 `SHA256SUMS.txt` 校验 SHA-256，把 `open.exe` 复制到 `%USERPROFILE%\.local\bin\open.exe`，若该目录不在**用户** `PATH` 中则追加进去（不改动已有项）并广播环境变量变更，最后运行 `open --version` 校验。

安装脚本就是本仓库里的纯文本 [`install.ps1`](install.ps1)，不放心可以先读再执行。需要固定版本时：

```powershell
$script = irm https://raw.githubusercontent.com/AndySze/wopen/main/install.ps1
& ([scriptblock]::Create($script)) -Version 1.0.0
```

新开一个终端（PowerShell、cmd、Git Bash 均可）即可使用 `open`。已经打开的终端仍使用旧 `PATH`。

### 从源码仓库安装

```powershell
.\install.cmd
```

```powershell
powershell -ExecutionPolicy Bypass -File .\install.ps1
```

在源码目录里，脚本会用 Go 构建 `open.exe`（指定 `-SkipBuild` 或没有 Go 时改用 `dist\open.exe`），然后按同样的流程安装。加上 `-FromRelease`（或任意发布相关选项，如 `-Version`）则改为下载已发布的 Release。在当前 PowerShell 会话里直接运行 `.\install.ps1` 会同时更新本会话的 `PATH`。

### 手动下载

每个 [Release](https://github.com/AndySze/wopen/releases) 包含：

| 文件 | 用途 |
| --- | --- |
| `wopen_<version>_windows_amd64.zip` | x64 Windows 用的 `open.exe` + README + LICENSE |
| `wopen_<version>_windows_arm64.zip` | Windows on Arm 版本 |
| `wopen_windows_amd64.zip`、`wopen_windows_arm64.zip` | 内容完全相同的固定文件名副本，供一行安装脚本使用（`releases/latest/download/...`） |
| `SHA256SUMS.txt` | 所有 zip 的 SHA-256 |
| `wopen.json` | 本次 Release 的 Scoop 清单 |
| `wopen_<version>_winget-manifests.zip` | 可直接提交的 WinGet 清单 |

把 `open.exe` 解压到任意 `PATH` 目录即可；或者保存为与 `install.ps1` 同级的 `dist\open.exe`，再运行 `.\install.cmd -SkipBuild`。

### 安装参数

| 参数 | 说明 |
| --- | --- |
| `-InstallDir <目录>` | 安装目录，默认 `%USERPROFILE%\.local\bin` |
| `-Version <版本>` | 下载指定版本（如 `1.0.0`），同时进入发布下载模式；默认最新版 |
| `-FromRelease` | 即使在源码目录中也下载 Release，而不是本地构建 |
| `-Repo <owner/name>` | 从其它 GitHub 仓库下载 Release（fork 场景），默认 `AndySze/wopen` |
| `-DownloadBaseUrl <url>` | 托管 `latest/download` 与 `download/v<版本>` 的基础地址，用于镜像或测试；默认 `https://github.com/<Repo>/releases` |
| `-SkipBuild` | 仅源码模式：不运行 `go build`，直接安装 `dist\open.exe` |
| `-NoPathUpdate` | 只复制文件，不修改用户 `PATH` |
| `-Uninstall` | 卸载 |

### 卸载

在源码目录中：

```powershell
.\install.cmd -Uninstall
```

没有克隆仓库时：

```powershell
$script = irm https://raw.githubusercontent.com/AndySze/wopen/main/install.ps1
& ([scriptblock]::Create($script)) -Uninstall
```

卸载会删除 `open.exe`。如果安装目录里还有其它文件（例如 `~\.local\bin` 里的其他工具），会保留目录和 `PATH` 项；否则目录和 `PATH` 项一并清理。

### 包管理器

每次 Release 都会自动生成两大 Windows 包管理器的清单：

- **Scoop** —— Release 附带 `wopen.json`，无需先添加 bucket，直接安装：

  ```powershell
  scoop install https://github.com/AndySze/wopen/releases/latest/download/wopen.json
  ```

  清单的 `bin` 是 `open.exe`，Scoop 会暴露 `open` 命令。通过 URL 安装的清单不会自动更新，重新执行该命令即可升级到最新版。维护 bucket 时把 Release 里的 `wopen.json` 复制到 `bucket\wopen.json` 即可（清单已带 `checkver`）。

- **WinGet** —— `wopen_<version>_winget-manifests.zip` 里是 `AndySze.wopen` 的清单（x64 与 arm64，`zip` + 嵌套 `portable` 安装器，命令别名 `open`）。首次提交到 [microsoft/winget-pkgs](https://github.com/microsoft/winget-pkgs) 并被接受后，可以这样安装：

  ```powershell
  winget install --id AndySze.wopen -e
  ```

  在正式收录前想先试用生成的清单：解压后执行 `winget install --manifest manifests\a\AndySze\wopen\<version>`。

### 备选：`go install`

```powershell
go install github.com/AndySze/wopen/cmd/open@latest
```

会把 `open.exe` 安装到 `%USERPROFILE%\go\bin`，该目录需要在 `PATH` 中。在本地仓库里也可以执行 `go install ./cmd/open`。

## 用法

```
open [选项] <目标> [<目标> ...]
open [选项] -a <应用> [<目标> ...]
```

### 选项

| 选项 | 说明 |
| --- | --- |
| `-a, --app <应用>` | 用指定应用打开：可执行文件名、完整路径或已注册的应用名（`chrome`、`msedge`、`notepad`、`explorer`、`wps` 等）；不带目标时仅启动应用 |
| `-e, --edit` | 用记事本打开文件 |
| `-R, --reveal` | 在资源管理器中定位并选中文件或目录 |
| `-b, --background` | 在后台打开，不切换到前台（尽力而为，见“已知限制”） |
| `-u, --url` | 强制把目标当作网址，自动补全协议 |
| `--dry-run` | 只打印将要执行的操作，不实际打开 |
| `-h, --help` | 显示帮助（也支持 `/?`） |
| `-v, --version` | 显示版本号 |

选项可以写在目标前面或后面；支持 `--` 结束选项、短选项合并（如 `-Rb`）、`-a App` / `-aApp` / `-a=App` / `--app=App`。

### 示例

```powershell
open .                                     # 打开当前目录
open ..                                    # 打开上级目录
open D:\work\docs                          # 打开指定目录
open baidu.com                             # https://baidu.com
open www.baidu.com/s?wd=golang             # https://www.baidu.com/s?wd=golang
open https://example.com/a?b=1&c=2         # 带协议的网址原样打开
open localhost:3000                        # http://localhost:3000
open 127.0.0.1:8080/api                    # http://127.0.0.1:8080/api
open test.pdf                              # 默认 PDF 阅读器
open test.jpg                              # 默认图片查看器
open "my file.docx"                        # 带空格的文件名
open a.pdf b.jpg c.mp4                     # 依次打开多个目标
open -a notepad test.txt                   # 用记事本打开
open -a msedge baidu.com                   # 指定 Edge 打开网址
open -a "C:\Program Files\App\app.exe" .   # 用完整路径指定的应用打开
open -a msedge                             # 仅启动 Edge
open -e notes.txt                          # 用记事本编辑
open -R test.pdf                           # 在资源管理器中定位并选中
open -b report.pdf                         # 后台打开，不抢焦点
open -u test.pdf                           # 强制当作网址 https://test.pdf
open --dry-run test.pdf                    # 预演，不实际打开
```

预演输出示例：

```
> open --dry-run . baidu.com test.pdf
[dry-run] 打开目录 "D:\work"
[dry-run] 默认浏览器打开 https://baidu.com
[dry-run] 用默认程序打开 "D:\work\test.pdf"
```

### 网址识别规则

1. **已存在的本地路径优先**：如果当前目录恰好有名为 `baidu.com` 的文件，`open baidu.com` 会打开该文件；用 `-u` 可强制按网址处理。
2. 带 `://` 的地址（`http`、`https`、`ftp`、`file` 等）以及 `mailto:`、`ms-settings:` 等已知协议原样交给系统。
3. 裸域名按 TLD 白名单补全 `https://`（`baidu.com`、`github.io`、`my-site.dev`、`中文.com` 等）；以 `www.` 开头的域名即使 TLD 不在白名单里也按网址处理。
4. `localhost`、IPv4、`[IPv6]` 以及 `.local`（mDNS）补全 `http://`。
5. 与常见文件扩展名冲突的后缀（`.md`、`.sh`、`.py`、`.rs`、`.cc`、`.pl`、`.pro`、`.zip`、`.mov`、`.one`、`.run`、`.pub` 等）**故意不**当作域名，所以拼错的 `open README.md` 会报“文件或目录不存在”，而不是悄悄打开一个网站。
6. 其余情况报错；确实想当网址时用 `-u`。

### 退出码

| 退出码 | 含义 |
| --- | --- |
| `0` | 全部成功 |
| `1` | 至少一个目标打开失败；其余有效目标仍会照常打开 |
| `2` | 用法或参数错误（未知选项、冲突的选项、缺少目标） |

### 提示语言

CLI 提示默认英文，在中文 Windows 显示语言下自动切换为中文。可用环境变量 `WOPEN_LANG` 覆盖：

```powershell
$env:WOPEN_LANG = "en"    # 强制英文
$env:WOPEN_LANG = "zh"    # 强制中文
```

## 工作原理

- **默认打开**：调用 `ShellExecuteW(NULL, "open", target, ...)`，由 Windows 选择处理程序：目录用资源管理器，文件用关联程序，网址用注册的协议处理程序（通常是默认浏览器）。调用前先以 STA 初始化 COM，因为部分 shell 扩展依赖它。全程不经过 `cmd.exe`，不存在命令注入面。
- **`-R`**：以原始命令行启动 `explorer.exe /select,"<路径>"`，避开 `explorer` 自身的引号解析怪癖。
- **`-a` 解析顺序**：显式路径（绝对路径、相对路径、当前目录下的文件）→ 注册表 `App Paths`（`HKCU`、`HKLM`、`HKLM\WOW6432Node`，尝试 `name` 与 `name.exe`）→ `PATH`。指向不存在文件的失效注册表项会被跳过。支持 `%VAR%`、`$VAR` 环境变量和 `~` 展开。
- **规划与执行分离**：每次调用先被转换为少量动作（`actShell` / `actReveal`），`--dry-run` 打印的就是这份计划，测试也直接检查它。
- **控制台输出**：标准输出/错误是真实控制台句柄时走 `WriteConsoleW`，即使在 GBK 代码页的旧 `cmd.exe` 里中文也不会乱码；管道和重定向时输出 UTF-8。

## 发布流程

Release 由 GitHub Actions 自动构建：

1. `scripts/package.ps1 -Version vX.Y.Z` 依次执行 `go vet`、`go test`，用 `-ldflags` 注入版本号并交叉编译 `windows/amd64` 与 `windows/arm64` 两个 `open.exe`，连同文档打包成 zip，根据 `packaging/` 里的模板渲染 Scoop 与 WinGet 清单，最后生成 `SHA256SUMS.txt`。
2. 推送形如 `v1.0.0` 的 tag 会触发 [`.github/workflows/release.yml`](.github/workflows/release.yml)，执行上述脚本并把全部产物发布为 GitHub Release。
3. 一行安装脚本始终从 `releases/latest/download/...` 下载，因此新 Release 发布后无需修改任何地址。

用 GitHub Actions 发版：

```powershell
# 同步更新 cmd/open/main.go 的默认 version 与 install.ps1 里的 $BuildVersion，然后：
git tag v1.0.0
git push origin v1.0.0
```

本地可以用 `./scripts/package.ps1 -Version v1.0.0` 预演整条流水线（产物在 `dist\release`）。

### 不用 GitHub Actions 也能发布

发布并不依赖 Actions 额度。公开仓库使用 GitHub 托管的标准 Runner 是免费的；如果工作流暂时用不了（私有仓库额度耗尽、设置了消费上限或账户受限），可以在本地构建，再用 GitHub CLI 上传同样的产物：

```powershell
# 仅首次：创建公开仓库并把 main 推上去
git init -b main
git add .
git commit -m "Initial commit"
gh repo create AndySze/wopen --public --source . --remote origin --push

# 每次发版：测试、构建、校验、打 tag、推送并创建 GitHub Release
./scripts/publish.ps1 -Version 1.0.0

./scripts/publish.ps1 -Version 1.0.0 -Draft    # 草稿 Release
./scripts/publish.ps1 -Version 1.0.0 -DryRun   # 只构建和校验，不打 tag、不推送、不发布
```

`scripts/publish.ps1` 需要 `git`、已登录的 `gh`（`gh auth login`）、干净的 Git 工作区和 GitHub 远程仓库（默认 `origin`）。推送前它会校验每个文件的 SHA-256、Scoop 清单版本号以及构建出的 `open.exe --version` 输出；不会覆盖已存在的 tag 或 Release；如果 tag 已推送但上传失败，按提示加 `-SkipBuild` 重试即可，无需重新编译。其它参数：`-Draft`、`-Prerelease`、`-NotesFile notes.md`、`-SkipTests`、`-SkipBuild`、`-AllowDirty`、`-DryRun`、`-Remote <name>`。

想完全手动操作？先运行 `./scripts/package.ps1 -Version 1.0.0`，创建并推送 tag `v1.0.0`，然后执行：

```powershell
$assets = (Get-ChildItem dist\release -File).FullName
gh release create v1.0.0 $assets --title "wopen v1.0.0" --generate-notes --verify-tag
```

或者在 GitHub 网页上 “Draft a new release” → 选择 tag `v1.0.0` → 把 `dist\release` 里的文件全部拖进去发布。一行安装脚本只依赖 `main` 分支上的 `install.ps1` 以及 Release 里的固定名压缩包 `wopen_windows_amd64.zip` / `wopen_windows_arm64.zip` 和 `SHA256SUMS.txt`；其余文件用于直接下载和包管理器。

## 项目结构

```
wopen/
├─ .github/workflows/
│  ├─ ci.yml         push / PR 时执行 vet、test、build
│  └─ release.yml    tag v* -> 测试、打包、创建 GitHub Release
├─ cmd/open/
│  ├─ main.go        入口、执行流程、帮助文本（中/英）
│  ├─ args.go        选项解析与校验
│  ├─ url.go         网址识别与补全
│  ├─ plan.go        目标分类与动作规划
│  ├─ win.go         ShellExecuteW、COM 初始化、资源管理器定位、App Paths 解析
│  ├─ i18n.go        语言检测（WOPEN_LANG / 系统显示语言）
│  ├─ console.go     UTF-16 控制台输出
│  └─ *_test.go      单元测试、真实启动测试、CLI 端到端测试
├─ packaging/
│  ├─ scoop/wopen.json                Scoop 清单模板
│  └─ winget/AndySze.wopen*.yaml      WinGet 清单模板
├─ scripts/
│  ├─ package.ps1    测试、交叉编译、渲染清单、生成校验和
│  └─ publish.ps1    本地构建 + 校验 + 打 tag + 推送 + 用 gh 创建 GitHub Release
├─ dist/                 本地构建产物（已被 git 忽略）
├─ install.ps1           一行安装脚本：源码目录内本地构建，否则下载并校验 Release
├─ install.cmd           源码目录内的一条命令入口
├─ README.md             英文说明（默认）
├─ README.zh-CN.md       中文说明
└─ LICENSE               MIT
```

## 开发与测试

```powershell
go test ./...                          # 运行全部测试
go vet ./...
go build -o dist\open.exe ./cmd/open   # 本地构建
./scripts/package.ps1 -Version v1.0.0  # 本地生成全部发布产物
```

测试覆盖：网址识别、参数解析、动作规划、应用路径解析、路径/波浪号/环境变量展开、中英文提示；通过一个无窗口的辅助程序做真实的 `ShellExecuteW` 启动与参数传递验证（不弹任何 GUI 窗口）；以及针对编译出的 `open.exe` 的端到端 `--dry-run` 与退出码验证。

## 已知限制

- 仅支持 Windows。
- `-a` 不解析需要通过协议激活的 UWP 应用；请改为指定可执行文件或直接传入协议 URL。
- `-R` 针对磁盘根目录（如 `D:\`）时没有上级目录可供选中。
- `-b` 是尽力而为：浏览器、资源管理器等单实例应用是否切到前台由应用自身决定。
- 打开没有默认关联的文件类型时，可能出现系统的“选择打开方式”对话框，或返回“没有为该文件类型关联任何程序”。
- 未实现 macOS `open` 的 `-W`（等待退出）、`-n`（新实例）、`-t`（默认文本编辑器，可用 `-e` 记事本代替）、`--args`。
- 通过 URL 安装的 Scoop 清单不会自动更新，需要重新执行安装命令或使用 bucket；WinGet 安装要等首次清单提交被上游接受后才可用。

## 许可证

[MIT](LICENSE)
