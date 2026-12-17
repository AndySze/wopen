package main

import (
	"fmt"
	"strings"
)

const (
	exitOK      = 0
	exitFailure = 1
	exitUsage   = 2
)

// options holds the parsed command-line flags.
type options struct {
	app        string
	appSet     bool
	edit       bool
	reveal     bool
	background bool
	forceURL   bool
	dryRun     bool
}

// parseArgs parses a getopt-style command line: flags and targets may be
// interleaved, "--" ends option parsing, short flags can be clustered
// ("-Rb") and -a accepts both "-a App", "-aApp" and "--app=App".
func parseArgs(argv []string) (opts options, targets []string, help, version bool, err error) {
	for i := 0; i < len(argv); i++ {
		arg := argv[i]
		if arg == "--" {
			targets = append(targets, argv[i+1:]...)
			break
		}
		if arg == "/?" {
			help = true
			continue
		}
		if arg == "-" || !strings.HasPrefix(arg, "-") {
			targets = append(targets, arg)
			continue
		}

		if strings.HasPrefix(arg, "--") {
			name, val, hasVal := strings.Cut(arg[2:], "=")
			switch name {
			case "help":
				if hasVal {
					return opts, nil, false, false, fmt.Errorf("%s", tr("option --help does not take a value", "选项 --help 不接受参数"))
				}
				help = true
			case "version":
				if hasVal {
					return opts, nil, false, false, fmt.Errorf("%s", tr("option --version does not take a value", "选项 --version 不接受参数"))
				}
				version = true
			case "app":
				if !hasVal {
					if i+1 >= len(argv) {
						return opts, nil, false, false, fmt.Errorf("%s", tr("option --app requires an application name or path", "选项 --app 需要一个应用名称或路径"))
					}
					i++
					val = argv[i]
				}
				opts.app, opts.appSet = val, true
			case "edit", "reveal", "background", "url", "dry-run":
				if hasVal {
					return opts, nil, false, false, fmt.Errorf(tr("option --%s does not take a value", "选项 --%s 不接受参数"), name)
				}
				switch name {
				case "edit":
					opts.edit = true
				case "reveal":
					opts.reveal = true
				case "background":
					opts.background = true
				case "url":
					opts.forceURL = true
				case "dry-run":
					opts.dryRun = true
				}
			default:
				return opts, nil, false, false, fmt.Errorf(tr("unknown option %s", "未知选项 %s"), quote(arg))
			}
			continue
		}

		// Short option cluster, e.g. -R, -Rb, -acode.
		cluster := []rune(arg[1:])
		for j := 0; j < len(cluster); j++ {
			switch c := cluster[j]; c {
			case 'h':
				help = true
			case 'v':
				version = true
			case 'e':
				opts.edit = true
			case 'R':
				opts.reveal = true
			case 'b':
				opts.background = true
			case 'u':
				opts.forceURL = true
			case 'a':
				if j+1 < len(cluster) {
					val := strings.TrimPrefix(string(cluster[j+1:]), "=")
					opts.app, opts.appSet = val, true
					j = len(cluster) // the rest of the cluster is the app name
				} else {
					if i+1 >= len(argv) {
						return opts, nil, false, false, fmt.Errorf("%s", tr("option -a requires an application name or path", "选项 -a 需要一个应用名称或路径"))
					}
					i++
					opts.app, opts.appSet = argv[i], true
				}
			default:
				return opts, nil, false, false, fmt.Errorf(tr("unknown option \"-%c\"", "未知选项 \"-%c\""), c)
			}
		}
	}

	if help || version {
		return opts, targets, help, version, nil
	}
	if err := opts.validate(targets); err != nil {
		return opts, nil, false, false, err
	}
	return opts, targets, false, false, nil
}

func (o options) validate(targets []string) error {
	if o.appSet {
		if strings.TrimSpace(o.app) == "" {
			return fmt.Errorf("%s", tr("-a/--app must not be empty", "-a/--app 不能为空"))
		}
		if o.reveal {
			return fmt.Errorf("%s", tr("-R/--reveal cannot be combined with -a/--app", "-R/--reveal 不能与 -a/--app 同时使用"))
		}
		if o.edit {
			return fmt.Errorf("%s", tr("-e/--edit cannot be combined with -a/--app", "-e/--edit 不能与 -a/--app 同时使用"))
		}
	}
	if o.reveal && o.edit {
		return fmt.Errorf("%s", tr("-R/--reveal cannot be combined with -e/--edit", "-R/--reveal 不能与 -e/--edit 同时使用"))
	}
	if o.reveal && o.forceURL {
		return fmt.Errorf("%s", tr("-R/--reveal cannot be combined with -u/--url", "-R/--reveal 不能与 -u/--url 同时使用"))
	}
	if o.edit && o.forceURL {
		return fmt.Errorf("%s", tr("-e/--edit cannot be combined with -u/--url", "-e/--edit 不能与 -u/--url 同时使用"))
	}
	if len(targets) == 0 && !o.appSet {
		return fmt.Errorf("%s", tr("missing target to open", "缺少要打开的目标"))
	}
	return nil
}
