//go:build windows

package main

import "zapretauto/internal/app"

// appVersion is set by the linker in build.sh.
var appVersion = "dev"
var edition = "installed"

func main() {
	if edition == "portable" {
		app.RunPortable(appVersion)
		return
	}
	app.Run(appVersion)
}
