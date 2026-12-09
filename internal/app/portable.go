//go:build windows

package app

import (
	"fmt"
	"os"
	"path/filepath"

	"golang.org/x/sys/windows"

	"zapretauto/internal/features/service"
	"zapretauto/internal/shared/buildinfo"
	"zapretauto/internal/shared/paths"
	"zapretauto/internal/shared/windowsui"
)

func RunPortable(version string) {
	buildinfo.Version = version
	exe, err := os.Executable()
	if err != nil {
		windowsui.MessageBox("ZapretAuto Portable", err.Error(), true)
		return
	}
	if !windowsui.IsAdmin() {
		verb := windows.StringToUTF16Ptr("runas")
		file := windows.StringToUTF16Ptr(exe)
		if err := windows.ShellExecute(0, verb, file, nil, nil, windows.SW_SHOWNORMAL); err != nil && err != windows.ERROR_CANCELLED {
			windowsui.MessageBox("ZapretAuto Portable", "Не удалось запросить права администратора: "+err.Error(), true)
		}
		return
	}

	paths.PortableDir = filepath.Join(filepath.Dir(exe), "data")
	if err := os.MkdirAll(paths.DataDir(), 0755); err != nil {
		windowsui.MessageBox("ZapretAuto Portable", "Не удалось создать папку данных: "+err.Error(), true)
		return
	}
	_ = windows.SetConsoleOutputCP(65001)
	fmt.Printf("ZapretAuto Portable %s\nДанные: %s\nОстановка: Ctrl+C.\n\n", version, paths.DataDir())
	if err := service.RunPortable(); err != nil {
		windowsui.MessageBox("ZapretAuto Portable", err.Error(), true)
	}
}
