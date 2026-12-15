//go:build windows

// ZapretAuto — тихая обёртка над zapret-discord-youtube (Flowseal).
//
// При первом запуске программа один раз запрашивает права (UAC), ставит себя
// службой Windows и спрашивает, запускаться ли при включении компьютера.
// Дальше служба работает молча: сама скачивает последнюю версию zapret,
// подбирает рабочую стратегию, следит за winws.exe и обновляется.
// Окно программы показывает состояние и позволяет включить/выключить обход.
package app

import (
	"fmt"
	"os"
	"os/exec"
	"strings"

	"golang.org/x/sys/windows/svc"

	"zapretauto/internal/entities/release"
	"zapretauto/internal/features/service"
	"zapretauto/internal/features/vpn"
	"zapretauto/internal/pages/desktop"
	"zapretauto/internal/shared/buildinfo"
	"zapretauto/internal/shared/logging"
	"zapretauto/internal/shared/paths"
	"zapretauto/internal/shared/windowsui"
)

func Run(version string) {
	buildinfo.Version = version
	cmd := ""
	if len(os.Args) > 1 {
		cmd = strings.ToLower(strings.TrimLeft(os.Args[1], "-/"))
	}

	// Служба запускается с аргументом "service"; проверка IsWindowsService — для старых установок без него.
	if cmd == "service" {
		service.RunService()
		return
	}
	if isService, err := svc.IsWindowsService(); err == nil && isService {
		service.RunService()
		return
	}

	switch cmd {
	case "vpn-helper":
		if len(os.Args) != 4 || vpn.Helper(os.Args[2], os.Args[3]) != nil {
			os.Exit(1)
		}
	case "":
		// Обычный запуск (двойной клик, ярлык): при необходимости установить/обновить, затем открыть окно.
		needInstall := !service.Query().Installed ||
			release.CompareVersions(strings.TrimPrefix(buildinfo.Version, "v"), service.InstalledVersion()) > 0
		if needInstall {
			if strings.Contains(version, "-alpha") && service.Query().Installed && !windowsui.AskYesNo("ZapretAuto Alpha", "Альфа-версия заменит установленную службу. Для теста без замены используйте Portable. Продолжить установку?") {
				return
			}
			if err := service.InstallInteractive(); err != nil {
				if err != service.ErrCancelled {
					windowsui.MessageBox("ZapretAuto", "Не удалось установить:\n\n"+err.Error()+"\n\nПодробности: "+paths.LogPath(), true)
				}
				os.Exit(1)
			}
			// Окно открываем уже из установленной копии — скачанный файл можно сразу удалить.
			if !service.IsInstalledCopy() {
				if err := startDetached(paths.InstalledExe()); err == nil {
					return
				}
			}
		}
		desktop.Run(false)
	case "tray":
		// A stale Windows Run entry must respect the current startup setting.
		if info := service.Query(); info.Installed && service.TrayEnabled() {
			desktop.Run(true)
		}
	case "tray-setting":
		requireAdminOrExit()
		if len(os.Args) != 3 || service.SetTrayEnabled(os.Args[2] == "on") != nil {
			os.Exit(1)
		}
	case "tray-reload":
		if service.Query().Installed {
			desktop.Run(true)
		}
	case "install":
		requireAdminOrExit()
		if err := service.Install(); err != nil {
			windowsui.MessageBox("ZapretAuto", "Не удалось установить:\n\n"+err.Error()+"\n\nПодробности: "+paths.LogPath(), true)
			os.Exit(1)
		}
	case "uninstall", "remove":
		if !windowsui.IsAdmin() {
			if err := service.RunElevatedWait("uninstall"); err != nil && err != service.ErrCancelled {
				windowsui.MessageBox("ZapretAuto", "Ошибка удаления:\n\n"+err.Error(), true)
			}
			return
		}
		if err := service.Uninstall(); err != nil {
			windowsui.MessageBox("ZapretAuto", "Ошибка удаления:\n\n"+err.Error(), true)
			os.Exit(1)
		}
		windowsui.Notify("ZapretAuto удалён полностью.\n\nЕсли вы добавляли папку в исключения Касперского или другого антивируса, " +
			"эту запись можно оттуда убрать.")
	case "start", "stop":
		// Запасной путь для кнопки «Включить/Выключить», если у пользователя нет прав на службу.
		requireAdminOrExit()
		err := service.SetRunning(cmd == "start")
		if err != nil {
			logging.Printf("%s: %v", cmd, err)
			os.Exit(1)
		}
	case "autostart":
		requireAdminOrExit()
		on := len(os.Args) > 2 && strings.EqualFold(os.Args[2], "on")
		if err := service.SetAutostart(on); err != nil {
			logging.Printf("автозапуск: %v", err)
			os.Exit(1)
		}
	case "run", "debug":
		// Запуск в консоли без службы — для отладки.
		service.RunConsole()
	case "update":
		requireAdminConsole()
		service.ForceUpdateCheck()
	case "select", "autoselect":
		requireAdminConsole()
		service.SelectStrategy()
	case "restart-service":
		// Служебная команда: перезапуск после самообновления.
		if err := service.RestartService(); err != nil {
			logging.Printf("перезапуск службы: %v", err)
		}
	case "status":
		service.PrintStatus()
	default:
		windowsui.AttachConsole()
		fmt.Println(`ZapretAuto — использование:
  ZapretAuto.exe             открыть программу (при первом запуске — установить)
  ZapretAuto.exe uninstall   остановить и удалить службу
  ZapretAuto.exe status      показать версию, стратегию и состояние
  ZapretAuto.exe update      проверить обновление сейчас
  ZapretAuto.exe select      заново подобрать стратегию
  ZapretAuto.exe run         запустить в консоли (отладка)`)
	}
}

func startDetached(exe string) error {
	cmd := exec.Command(exe)
	cmd.Dir = os.Getenv("SystemRoot") // не держим папку программы рабочей — её можно будет удалить
	return cmd.Start()
}

func requireAdminOrExit() {
	if !windowsui.IsAdmin() {
		os.Exit(1)
	}
}

func requireAdminConsole() {
	if !windowsui.IsAdmin() {
		fmt.Println("Нужны права администратора: запустите из консоли от имени администратора.")
		os.Exit(1)
	}
}
