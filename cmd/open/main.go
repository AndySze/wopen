// Command open is a macOS-style "open" command for Windows.
//
// It opens directories in File Explorer, files with their default associated
// program, and URLs in the default browser. See helpText for usage.
package main

import (
	"os"
)

// version can be overridden at build time:
//
//	go build -ldflags "-X main.version=1.2.3" ./cmd/open
var version = "1.0.0"

func main() {
	uninit := initCOM()
	code := run(os.Args[1:])
	uninit()
	os.Exit(code)
}

func run(argv []string) int {
	opts, targets, wantHelp, wantVersion, err := parseArgs(argv)
	if err != nil {
		errorf("open: %v\n", err)
		errorf("%s\n", tr("Run 'open --help' for usage.", "用 open --help 查看用法。"))
		return exitUsage
	}
	if wantHelp {
		printf("%s", helpText())
		return exitOK
	}
	if wantVersion {
		printf("open %s\n", version)
		return exitOK
	}

	cwd, err := os.Getwd()
	if err != nil {
		errorf("open: "+tr("cannot determine the current directory: %v", "无法获取当前目录: %v")+"\n", err)
		return exitFailure
	}
	home, err := os.UserHomeDir()
	if err != nil {
		home = os.Getenv("USERPROFILE")
	}

	steps := buildPlan(opts, targets, cwd, home, resolveApp)
	code := exitOK
	for _, st := range steps {
		if st.err != nil {
			errorf("open: %v\n", st.err)
			code = exitFailure
			continue
		}
		a := st.act
		if opts.dryRun {
			printf("[dry-run] %s\n", a.label)
			continue
		}
		if err := executeAction(a); err != nil {
			errorf("open: "+tr("failed to %s: %v", "%s 失败: %v")+"\n", a.label, err)
			code = exitFailure
		}
	}
	return code
}

func helpText() string {
	if currentLang == langZH {
		return helpTextZH
	}
	return helpTextEN
}

const helpTextEN = `open (wopen) — a macOS-style "open" command for Windows

Usage:
  open [options] <target> [<target> ...]
  open [options] -a <app> [<target> ...]

Targets:
  directory       Open in File Explorer
  file            Open with the program associated with its file type
                  (e.g. .pdf, .jpg, .docx)
  URL             Open in the default browser
  multiple        Open each target in order

  Scheme-less URLs are completed automatically:
    baidu.com            -> https://baidu.com
    www.example.com/path -> https://www.example.com/path
    localhost:3000       -> http://localhost:3000
    127.0.0.1:8080/api   -> http://127.0.0.1:8080/api
  An existing local path always takes precedence over URL detection.

Options:
  -a, --app <app>     Open with the given application: an executable name, a full
                      path, or a registered app name (chrome, msedge, notepad,
                      explorer, wps, ...). Without targets, just launch the app.
  -e, --edit          Open files in Notepad
  -R, --reveal        Reveal and select the file or directory in File Explorer
  -b, --background    Open in the background without bringing it to the foreground
  -u, --url           Treat every target as a URL (adds a scheme when missing)
      --dry-run       Print what would be done without opening anything
  -h, --help          Show this help
  -v, --version       Show version

Examples:
  open .                                     Open the current directory
  open ..                                    Open the parent directory
  open baidu.com                             Open Baidu in the default browser
  open test.pdf                              Open with the default PDF reader
  open test.jpg                              Open with the default image viewer
  open "my file.docx"                        Open a file name containing spaces
  open -a msedge baidu.com                   Open a URL in Microsoft Edge
  open -a notepad test.txt                   Open a file in Notepad
  open -a "C:\Program Files\App\app.exe" .   Open with an app given by full path
  open -e notes.txt                          Edit in Notepad
  open -R test.pdf                           Reveal test.pdf in File Explorer
  open --dry-run test.pdf                    Show what would run, without opening
  open a.pdf b.jpg c.mp4                     Open multiple files in order

Environment:
  WOPEN_LANG=en|zh    Force CLI messages to English or Chinese
                      (default: follows the Windows display language)
`

const helpTextZH = `open (wopen) — 类 macOS 的 Windows 命令行打开工具

用法:
  open [选项] <目标> [<目标> ...]
  open [选项] -a <应用> [<目标> ...]

目标:
  目录            用资源管理器打开
  文件            用系统默认关联的程序打开（如 .pdf、.jpg、.docx 等）
  网址            用默认浏览器打开
  多个目标        依次打开

  未写协议的网址会自动补全:
    baidu.com            -> https://baidu.com
    www.example.com/path -> https://www.example.com/path
    localhost:3000       -> http://localhost:3000
    127.0.0.1:8080/api   -> http://127.0.0.1:8080/api
  已存在的同名文件优先于网址识别。

选项:
  -a, --app <应用>    用指定应用打开：可执行文件名、完整路径或已注册的应用名
                      （如 chrome、msedge、notepad、explorer、wps）；不带目标时仅启动应用
  -e, --edit          用记事本打开文件
  -R, --reveal        在资源管理器中定位并选中文件或目录
  -b, --background    在后台打开，不切换到前台
  -u, --url           强制将目标视为网址（自动补全协议）
      --dry-run       只打印将要执行的操作，不实际打开
  -h, --help          显示此帮助
  -v, --version       显示版本号

示例:
  open .                         打开当前目录
  open ..                        打开上级目录
  open baidu.com                 用默认浏览器打开百度
  open test.pdf                  用默认 PDF 阅读器打开
  open test.jpg                  用默认图片查看器打开
  open "my file.docx"            打开带空格的文件名
  open -a msedge baidu.com       指定 Edge 打开网址
  open -a notepad test.txt       用记事本打开
  open -a "C:\Program Files\App\app.exe" .   用完整路径指定的应用打开
  open -e notes.txt              用记事本编辑
  open -R test.pdf               在资源管理器中定位 test.pdf
  open --dry-run test.pdf        查看实际会执行什么
  open a.pdf b.jpg c.mp4         一次打开多个文件

环境变量:
  WOPEN_LANG=en|zh    强制 CLI 提示使用英文或中文
                      （默认跟随 Windows 显示语言）
`
