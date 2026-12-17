// Command flywheel-desktop is the flywheel harness as a desktop window: workshops, units,
// the live ledger log, browser and desktop actions, and a command line, built with Wails.
// It is its own module so the flywheel CLI stays standard library only.
package main

import (
	"embed"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
)

//go:embed all:frontend
var frontend embed.FS

// version is the build's version, "dev" unless set with -ldflags "-X main.version=VERSION".
var version = "dev"

func main() {
	cleanupOldExes()

	dir := flag.String("dir", "", "the project directory whose .flywheel ledger the window shows (default: the last project)")
	bin := flag.String("flywheel", os.Getenv("FLYWHEEL_BIN"), "the flywheel binary commands run through (default: next to this program, else on PATH)")
	flag.Parse()
	if *dir == "" && flag.NArg() > 0 {
		*dir = flag.Arg(0)
	}
	FixPath() // before FindFlywheel: a Finder or Start-menu launch has a bare PATH

	settingsDir := SettingsDir()
	settings, err := LoadSettings(settingsDir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "flywheel-desktop: %v\n", err)
	}
	cwd, _ := os.Getwd()
	abs, err := StartDir(*dir, settings, cwd)
	if err != nil {
		log.Fatalf("flywheel-desktop: %v", err)
	}
	if abs != "" && !hasLedger(abs) {
		fmt.Fprintf(os.Stderr, "flywheel-desktop: %s has no .flywheel ledger; run flywheel init there or open another project\n", abs)
	}
	fw, err := FindFlywheel(*bin)
	if err != nil {
		fmt.Fprintf(os.Stderr, "flywheel-desktop: %v (commands will fail until it is found)\n", err)
		fw = "flywheel"
	}

	assets, err := fs.Sub(frontend, "frontend")
	if err != nil {
		log.Fatalf("flywheel-desktop: frontend assets: %v", err)
	}
	svc := NewApp("", fw, time.Now)
	svc.settingsDir = settingsDir
	app := application.New(application.Options{
		Name:        "flywheel",
		Description: "The flywheel harness in one window: workshops, units, the live ledger and a command line",
		Services:    []application.Service{application.NewService(svc)},
		Assets:      application.AssetOptions{Handler: application.BundledAssetFileServer(assets)},
		Mac:         application.MacOptions{ApplicationShouldTerminateAfterLastWindowClosed: true},
	})
	win := app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:            windowTitle(abs),
		Width:            1440,
		Height:           900,
		MinWidth:         900,
		MinHeight:        560,
		BackgroundColour: application.NewRGB(0x0d, 0x11, 0x17),
		URL:              "/",
	})
	svc.setTitle = func(title string) { win.SetTitle(title) }
	svc.pickDir = func(start string) (string, error) {
		d := app.Dialog.OpenFile().
			CanChooseDirectories(true).
			CanChooseFiles(false).
			CanCreateDirectories(false).
			SetTitle("Open a flywheel project").
			SetButtonText("Open").
			AttachToWindow(win)
		if start != "" {
			d = d.SetDirectory(start)
		}
		return d.PromptForSingleSelection()
	}
	if abs != "" {
		// remembers it as the last project; the title is already set
		if _, err := svc.SwitchProject(abs); err != nil {
			fmt.Fprintf(os.Stderr, "flywheel-desktop: %v\n", err)
		}
	}
	if err := app.Run(); err != nil {
		log.Fatalf("flywheel-desktop: %v", err)
	}
}

// cleanupOldExes deletes leftover <name>.old backups next to this executable, left by a
// self-update that did not restart cleanly. Best effort: any error is ignored.
func cleanupOldExes() {
	exe, err := os.Executable()
	if err != nil {
		return
	}
	matches, _ := filepath.Glob(filepath.Join(filepath.Dir(exe), "*.old"))
	for _, m := range matches {
		_ = os.Remove(m)
	}
}
