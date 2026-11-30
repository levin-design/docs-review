package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	app "reviewdoc/internal"
)

func main() { os.Exit(run(os.Args[1:])) }

func run(args []string) int {
	if len(args) == 0 {
		usage()
		return 2
	}
	switch args[0] {
	case "build-screen":
		return runBuildScreen(args[1:])
	case "settings":
		return runSettings(args[1:])
	case "extension":
		return runExtension(args[1:])
	case "server":
		return app.RunServer()
	case "hook-render-plan":
		return app.RunHookRenderPlan()
	case "-h", "--help", "help":
		usage()
		return 0
	}
	usage()
	return 2
}

func usage() {
	fmt.Fprintln(os.Stderr, `usage:
  reviewdoc build-screen plan|screen|doc|html <path> [--slug S] [--out DIR] [--no-open] [--no-server]
  reviewdoc settings show | set <name> <value> | reset
  reviewdoc extension status | install [--vsix FILE] | decline
  reviewdoc server
  reviewdoc hook-render-plan`)
}

type buildOpts struct {
	kind, path, slug, out string
	noOpen, noServer      bool
}

func parseBuildArgs(args []string) (buildOpts, bool) {
	var o buildOpts
	if len(args) == 0 {
		return o, false
	}
	o.kind = args[0]
	switch o.kind {
	case "plan", "screen", "doc", "html":
	default:
		return o, false
	}
	for i := 1; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--slug" && i+1 < len(args):
			i++
			o.slug = args[i]
		case strings.HasPrefix(a, "--slug="):
			o.slug = strings.TrimPrefix(a, "--slug=")
		case a == "--out" && i+1 < len(args):
			i++
			o.out = args[i]
		case strings.HasPrefix(a, "--out="):
			o.out = strings.TrimPrefix(a, "--out=")
		case a == "--no-open":
			o.noOpen = true
		case a == "--no-server":
			o.noServer = true
		case !strings.HasPrefix(a, "-") && o.path == "":
			o.path = a
		default:
			return o, false
		}
	}
	return o, o.path != ""
}

func emitJSON(v any) {
	data, _ := json.Marshal(v)
	fmt.Println(string(data))
}

func emittedError(code int, err error) int {
	var unsup *app.UnsupportedError
	var dis *app.DisabledError
	switch {
	case errors.As(err, &unsup):
		emitJSON(map[string]any{"ok": false, "reason": "unsupported", "message": unsup.Message})
		return 4
	case errors.As(err, &dis):
		emitJSON(map[string]any{"ok": false, "reason": "disabled", "setting": dis.Setting})
		return 3
	}
	msg := err.Error()
	if strings.HasPrefix(msg, "invalid slug") || strings.Contains(msg, "page would be written outside") ||
		strings.Contains(msg, "unknown kind") {
		emitJSON(map[string]any{"ok": false, "error": msg})
		return 2
	}
	emitJSON(map[string]any{"ok": false, "error": msg})
	return 1
}

func runBuildScreen(args []string) int {
	o, ok := parseBuildArgs(args)
	if !ok {
		usage()
		return 2
	}
	home := app.HomeDir()
	htmlKind := o.kind == "html"

	if htmlKind && app.IsFileURL(o.path) {
		p, err := app.FileURLPath(o.path)
		if err != nil {
			emittedError(4, err)
			return 4
		}
		o.path = p
	}
	if !(htmlKind && app.IsURL(o.path)) {
		if info, err := os.Stat(o.path); err != nil || info.IsDir() {
			emitJSON(map[string]any{"ok": false, "error": "no such file: " + o.path})
			return 1
		}
	}
	if htmlKind && o.out != "" {
		emitJSON(map[string]any{"ok": false, "error": "--out is not supported for html: the page is served by the review server"})
		return 2
	}

	port := 0
	if htmlKind {
		if err := app.CheckHTML(o.path, o.slug, home); err != nil {
			return emittedError(4, err)
		}
		why := ""
		if o.noServer {
			why = "--no-server was given"
		} else {
			port, why = app.EnsureServer(home, 3*time.Second, true)
		}
		if port == 0 {
			emitJSON(map[string]any{"ok": false, "reason": "needs-server",
				"message": "HTML review needs the local review server: " + why})
			return 5
		}
	}

	// For non-HTML pages the server is not needed before the build, so start it
	// in the background and let a cold start hide inside the build.
	var asyncPort int
	var asyncWhy string
	var asyncDone chan struct{}
	if !htmlKind && o.out == "" && !o.noServer {
		asyncDone = make(chan struct{})
		go func() {
			asyncPort, asyncWhy = app.EnsureServer(home, 3*time.Second, false)
			close(asyncDone)
		}()
	}

	result, err := app.BuildPage(o.kind, o.path, o.slug, o.out, home)
	if err != nil {
		return emittedError(1, err)
	}

	if port != 0 {
		result.URL = fmt.Sprintf("http://127.0.0.1:%d/review/%s.html", port, result.Slug)
		result.Server = true
	} else if asyncDone != nil {
		<-asyncDone
		if asyncPort != 0 {
			result.URL = fmt.Sprintf("http://127.0.0.1:%d/review/%s.html", asyncPort, result.Slug)
			result.Server = true
		} else {
			result.ServerNote = asyncWhy
		}
	}

	if result.New && !o.noOpen && os.Getenv("REVIEW_DOC_NO_OPEN") == "" && app.LoadSettings(home).AutoOpen {
		result.Opened = app.OpenPage(result.URL)
	}
	if result.New {
		result.OfferExtension = app.ShouldOfferExtension(home)
	}
	emitJSON(result)
	return 0
}

func onOff(b bool) string {
	if b {
		return "on"
	}
	return "off"
}

func showSettings(cfg app.Settings) string {
	var b strings.Builder
	rows := [][2]string{
		{"stale-hours", fmt.Sprintf("%d", cfg.StaleHours)},
		{"auto-open", onOff(cfg.AutoOpen)},
		{"tooltips", onOff(cfg.ShowTips)},
		{"md", onOff(cfg.Kinds["md"])},
		{"html", onOff(cfg.Kinds["html"])},
		{"plan", onOff(cfg.Kinds["plan"])},
		{"choice", onOff(cfg.Kinds["choice"])},
		{"language", cfg.Language},
	}
	for _, r := range rows {
		b.WriteString(fmt.Sprintf("%-12s %s\n", r[0], r[1]))
	}
	return strings.TrimRight(b.String(), "\n")
}

func runSettings(args []string) int {
	home := app.HomeDir()
	switch {
	case len(args) == 1 && args[0] == "show":
		fmt.Println(showSettings(app.LoadSettings(home)))
		fmt.Printf("\nfile: %s\n", app.ConfigPath(home))
		return 0
	case len(args) == 3 && args[0] == "set":
		cfg, err := app.SetValue(args[1], args[2], home)
		if err != nil {
			fmt.Fprintln(os.Stderr, "error: "+err.Error())
			return 2
		}
		fmt.Println(showSettings(cfg))
		return 0
	case len(args) == 1 && args[0] == "reset":
		cfg, err := app.ResetSettings(home)
		if err != nil {
			fmt.Fprintln(os.Stderr, "error: "+err.Error())
			return 2
		}
		fmt.Println(showSettings(cfg))
		return 0
	}
	fmt.Fprintln(os.Stderr, "usage: settings show | set <name> <value> | reset")
	return 2
}

func runExtension(args []string) int {
	home := app.HomeDir()
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, "usage: extension status | install [--vsix FILE] | decline")
		return 2
	}
	switch args[0] {
	case "status":
		emitJSON(app.ExtensionStatusFor(home))
		return 0
	case "install":
		vsix := ""
		for i := 1; i < len(args); i++ {
			if args[i] == "--vsix" && i+1 < len(args) {
				i++
				vsix = args[i]
			} else if strings.HasPrefix(args[i], "--vsix=") {
				vsix = strings.TrimPrefix(args[i], "--vsix=")
			}
		}
		res := app.InstallExtension(vsix, home)
		emitJSON(res)
		if ok, _ := res["ok"].(bool); ok {
			return 0
		}
		return 1
	case "decline":
		emitJSON(app.DeclineExtension(home))
		return 0
	}
	fmt.Fprintln(os.Stderr, "usage: extension status | install [--vsix FILE] | decline")
	return 2
}
