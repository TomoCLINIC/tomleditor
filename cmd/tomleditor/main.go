// Command tomleditor edits the TOML data of a Git repository through forms
// described by its _tomleditor.toml, and saves (commits) and publishes
// (pushes) the changes.
//
//	tomleditor [dir]
//
// Without dir, the repository opened last time is opened.
package main

import (
	"embed"
	"flag"
	"fmt"
	"image"
	_ "image/png"
	"os"

	"github.com/guigui-gui/guigui"
	"github.com/hajimehoshi/ebiten/v2"

	"github.com/TomoCLINIC/tomleditor/internal/app"
	"github.com/TomoCLINIC/tomleditor/internal/ui"
)

// version is set when releasing: -ldflags "-X main.version=2026.12.14".
var version = "dev"

//go:embed icons/*.png
var icons embed.FS

// windowIcons returns the icons of the window (Windows and Linux; macOS
// uses the icon of the application bundle).
func windowIcons() []image.Image {
	var imgs []image.Image
	for _, s := range []int{16, 32, 48, 256} {
		f, err := icons.Open(fmt.Sprintf("icons/%d.png", s))
		if err != nil {
			continue
		}
		img, _, err := image.Decode(f)
		f.Close()
		if err == nil {
			imgs = append(imgs, img)
		}
	}
	return imgs
}

func main() {
	showVersion := flag.Bool("version", false, "print the version and exit")
	flag.Usage = func() {
		fmt.Fprintln(os.Stderr, "usage: tomleditor [-version] [dir]")
	}
	flag.Parse()
	if *showVersion {
		fmt.Println("tomleditor", version)
		return
	}
	if flag.NArg() > 1 {
		flag.Usage()
		os.Exit(2)
	}
	app.SetupPath()
	ebiten.SetWindowIcon(windowIcons())
	root := ui.NewRoot(flag.Arg(0))
	err := guigui.Run(root, &guigui.RunOptions{
		Title:         "tomleditor",
		WindowSize:    image.Pt(1100, 800),
		WindowMinSize: image.Pt(720, 480),
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
