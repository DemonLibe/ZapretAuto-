//go:build windows

package main

import "zapretauto/internal/app"

// appVersion is set by the linker in build.sh.
var appVersion = "dev"

func main() {
	app.Run(appVersion)
}
