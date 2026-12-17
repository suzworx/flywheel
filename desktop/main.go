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

func main() {
	dir := flag.String("dir", ".", "the directory whose .flywheel ledger the window shows")
	bin := flag.String("flywheel", os.Getenv("FLYWHEEL_BIN"), "the flywheel binary commands run through (default: next to this program, else on PATH)")
	flag.Parse()
	if flag.NArg() > 0 {
		*dir = flag.Arg(0)
	}
	abs, err := filepath.Abs(*dir)
	if err != nil {
		log.Fatalf("flywheel-desktop: resolve %s: %v", *dir, err)
	}
	if st, err := os.Stat(filepath.Join(abs, ".flywheel")); err != nil || !st.IsDir() {
		fmt.Fprintf(os.Stderr, "flywheel-desktop: %s has no .flywheel ledger; run flywheel init there or pass --dir\n", abs)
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
	app := application.New(application.Options{
		Name:        "flywheel",
		Description: "The flywheel harness in one window: workshops, units, the live ledger and a command line",
		Services:    []application.Service{application.NewService(NewApp(abs, fw, time.Now))},
		Assets:      application.AssetOptions{Handler: application.BundledAssetFileServer(assets)},
		Mac:         application.MacOptions{ApplicationShouldTerminateAfterLastWindowClosed: true},
	})
	app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:            "flywheel · " + filepath.Base(abs),
		Width:            1440,
		Height:           900,
		MinWidth:         900,
		MinHeight:        560,
		BackgroundColour: application.NewRGB(0x0d, 0x11, 0x17),
		URL:              "/",
	})
	if err := app.Run(); err != nil {
		log.Fatalf("flywheel-desktop: %v", err)
	}
}
