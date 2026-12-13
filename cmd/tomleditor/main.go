// Command tomleditor edits the TOML data of a Git repository through forms
// described by its _tomleditor.toml, and saves (commits) and publishes
// (pushes) the changes.
//
//	tomleditor [dir]
//
// Without dir, the repository opened last time is opened.
package main

import (
	"flag"
	"fmt"
	"image"
	"os"

	"github.com/guigui-gui/guigui"

	"github.com/TomoCLINIC/tomleditor/internal/ui"
)

func main() {
	flag.Usage = func() {
		fmt.Fprintln(os.Stderr, "usage: tomleditor [dir]")
	}
	flag.Parse()
	if flag.NArg() > 1 {
		flag.Usage()
		os.Exit(2)
	}
	root := ui.NewRoot(flag.Arg(0))
	defer root.Close()
	err := guigui.Run(root, &guigui.RunOptions{
		Title:         "tomleditor",
		WindowSize:    image.Pt(1100, 800),
		WindowMinSize: image.Pt(720, 480),
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		root.Close()
		os.Exit(1)
	}
}
