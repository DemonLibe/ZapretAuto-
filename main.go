//go:build windows

package main

import (
	"fmt"
	"os"

	"zapretauto/internal/app"
	"zapretauto/internal/shared/windowsui"
)

// appVersion is set by the linker in build.sh.
var appVersion = "dev"
var edition = "installed"

func main() {
	if len(os.Args) == 2 && os.Args[1] == "--version" {
		windowsui.AttachConsole()
		fmt.Println(appVersion)
		return
	}
	if edition == "portable" {
		app.RunPortable(appVersion)
		return
	}
	app.Run(appVersion)
}
