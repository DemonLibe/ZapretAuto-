// macos-preview checks the two upstream release feeds for the macOS experiment.
package main

import (
	"fmt"
	"os"

	"zapretauto/internal/entities/release"
)

func main() {
	sources := []struct {
		name string
		repo string
	}{
		{"Оригинальный движок zapret", "bol-van/zapret"},
		{"ZapretAuto", "DemonLibe/ZapretAuto-"},
	}

	failed := false
	for _, source := range sources {
		version, err := release.LatestReleaseTag(source.repo)
		if err != nil {
			fmt.Fprintf(os.Stderr, "%s: проверка не удалась: %v\n", source.name, err)
			failed = true
			continue
		}
		fmt.Printf("%s: последний релиз v%s (%s)\n", source.name, version, source.repo)
	}
	if failed {
		os.Exit(1)
	}
}
