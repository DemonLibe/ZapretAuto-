//go:build windows

package service

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
	"golang.org/x/sys/windows/svc"
	"golang.org/x/sys/windows/svc/mgr"

	"zapretauto/internal/entities/release"
	"zapretauto/internal/entities/settings"
	"zapretauto/internal/shared/buildinfo"
	"zapretauto/internal/shared/logging"
	"zapretauto/internal/shared/paths"
	"zapretauto/internal/shared/windowsui"
)

// Пользовательские коды управления службой (128–255).
const (
	ctlUpdate svc.Cmd = 128
	ctlSelect svc.Cmd = 129
)

type handler struct{}

func (handler) Execute(_ []string, r <-chan svc.ChangeRequest, s chan<- svc.Status) (bool, uint32) {
	s <- svc.Status{State: svc.StartPending}
	mutex, err := reserveEngine()
	if err != nil {
		logging.Printf("запуск службы: %v", err)
		return true, 1
	}
	defer windows.CloseHandle(mutex)
	eng := newEngine()
	stop := make(chan struct{})
	done := make(chan struct{})
	go func() { eng.Run(stop); close(done) }()
	s <- svc.Status{State: svc.Running, Accepts: svc.AcceptStop | svc.AcceptShutdown}

	for c := range r {
		switch c.Cmd {
		case svc.Interrogate:
			s <- c.CurrentStatus
		case svc.Stop, svc.Shutdown:
			s <- svc.Status{State: svc.StopPending}
			close(stop)
			select {
			case <-done:
			case <-time.After(20 * time.Second):
			}
			return false, 0
		case ctlUpdate:
			eng.request(reqUpdate)
		case ctlSelect:
			eng.request(reqSelect)
		case ctlAutostartOn, ctlAutostartOff:
			on := c.Cmd == ctlAutostartOn
			go func() {
				if err := SetAutostart(on); err != nil {
					logging.Printf("автозапуск: %v", err)
				}
			}()
		}
	}
	return false, 0
}

func SetRunning(running bool) error {
	m, err := mgr.Connect()
	if err != nil {
		return err
	}
	defer m.Disconnect()
	s, err := m.OpenService(serviceName)
	if err != nil {
		return err
	}
	defer s.Close()
	if running {
		return s.Start()
	}
	stopService(s)
	return nil
}

func RunService() {
	if err := svc.Run(serviceName, handler{}); err != nil {
		logging.Printf("служба: %v", err)
	}
}

func RunConsole() {
	windowsui.AttachConsole()
	if !windowsui.IsAdmin() {
		fmt.Println("Нужны права администратора.")
		return
	}
	if serviceRunning() {
		fmt.Println("Служба ZapretAuto уже работает. Сначала: ZapretAuto.exe uninstall")
		return
	}
	if err := runForeground(); err != nil {
		fmt.Println(err)
	}
}

// RunPortable uses the same engine as the service and keeps it in the foreground.
func RunPortable() error {
	if info := Query(); info.Installed && info.State != windows.SERVICE_STOPPED {
		return errors.New("сначала отключите ZapretAuto в установленной версии")
	}
	return runForeground()
}

func runForeground() error {
	mutex, err := reserveEngine()
	if err != nil {
		return err
	}
	defer windows.CloseHandle(mutex)

	logging.EnableConsole()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	newEngine().Run(ctx.Done())
	return nil
}

// The portable process and the Windows service share the WinDivert driver.
func reserveEngine() (windows.Handle, error) {
	name := windows.StringToUTF16Ptr(`Global\ZapretAutoEngine`)
	mutex, err := windows.CreateMutex(nil, false, name)
	if err != nil {
		if mutex != 0 {
			windows.CloseHandle(mutex)
		}
		return 0, fmt.Errorf("другой экземпляр ZapretAuto использует движок или не удалось получить доступ: %w", err)
	}
	return mutex, nil
}

func Install() error {
	self, err := os.Executable()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(paths.DataDir(), 0o755); err != nil {
		return err
	}
	logging.Printf("установка из %s", self)

	m, err := mgr.Connect()
	if err != nil {
		return err
	}
	defer m.Disconnect()

	// Остановить старую копию, чтобы можно было перезаписать exe. Её тип запуска сохраняем.
	startType := uint32(0)
	prev := Query()
	if prev.Installed {
		startType = mgr.StartManual
		if prev.Autostart {
			startType = mgr.StartAutomatic
		}
	}
	if s, err := m.OpenService(serviceName); err == nil {
		stopService(s)
		_ = s.Delete()
		s.Close()
		waitServiceGone(m, serviceName)
	}

	// Оригинальная служба "zapret" из service.bat конфликтует (обе захватывают трафик через WinDivert).
	if s, err := m.OpenService("zapret"); err == nil {
		logging.Printf("удаляю старую службу zapret (из service.bat), чтобы не было конфликта")
		stopService(s)
		_ = s.Delete()
		s.Close()
	}
	killStrayWinws()

	if !strings.EqualFold(filepath.Clean(self), filepath.Clean(paths.InstalledExe())) {
		// Значок в трее и окно старой версии держат exe — закрываем их, а сам файл
		// переименовываем (это можно и с занятым файлом) и кладём новый рядом.
		killInstalledInstances()
		old := paths.InstalledExe() + ".old"
		_ = os.Remove(old)
		if _, err := os.Stat(paths.InstalledExe()); err == nil {
			if err := os.Rename(paths.InstalledExe(), old); err != nil {
				return fmt.Errorf("замена exe: %w", err)
			}
		}
		if err := release.CopyFile(self, paths.InstalledExe()); err != nil {
			_ = os.Rename(old, paths.InstalledExe())
			return fmt.Errorf("копирование exe: %w", err)
		}
	}

	// Если exe лежит в распакованной папке zapret — берём её как стартовую версию
	// (работает даже без доступа к GitHub). Иначе служба скачает всё сама.
	importNearby(filepath.Dir(self))
	settings.LoadConfig() // создаёт config.json с настройками по умолчанию

	// Первая установка: автозапуск — только если пользователь согласен.
	if startType != mgr.StartAutomatic && startType != mgr.StartManual {
		startType = mgr.StartManual
		if windowsui.AskYesNo("ZapretAuto",
			"Запускать ZapretAuto автоматически при включении компьютера?\n\n"+
				"Да — Discord и YouTube будут работать сразу после включения (рекомендуется).\n"+
				"Нет — обход будет включаться, только когда вы откроете ZapretAuto и нажмёте «Включить».\n\n"+
				"Это можно поменять в любой момент в окне программы.") {
			startType = mgr.StartAutomatic
		}
	}

	s, err := m.CreateService(serviceName, paths.InstalledExe(), mgr.Config{
		DisplayName:  displayName,
		Description:  description,
		StartType:    startType,
		ErrorControl: mgr.ErrorNormal,
	}, "service")
	if err != nil {
		return fmt.Errorf("создание службы: %w", err)
	}
	defer s.Close()
	_ = s.SetRecoveryActions([]mgr.RecoveryAction{
		{Type: mgr.ServiceRestart, Delay: 10 * time.Second},
		{Type: mgr.ServiceRestart, Delay: 30 * time.Second},
		{Type: mgr.ServiceRestart, Delay: 2 * time.Minute},
	}, 24*60*60)
	_ = s.SetRecoveryActionsOnNonCrashFailures(true)

	allowUsersStartStop(s)
	if err := setTrayAutorun((!prev.Installed && startType == mgr.StartAutomatic) || (prev.Installed && TrayEnabled())); err != nil {
		return fmt.Errorf("автозагрузка значка: %w", err)
	}
	recordTCPTimestamps()
	addDefenderExclusion()
	registerUninstallEntry()
	createShortcuts()
	askThirdPartyAVExclusion()

	if startType == mgr.StartAutomatic || prev.State == windows.SERVICE_RUNNING {
		if err := s.Start(); err != nil {
			return fmt.Errorf("запуск службы: %w", err)
		}
	}
	logging.Printf("служба ZapretAuto %s установлена, автозапуск: %t", buildinfo.Version, startType == mgr.StartAutomatic)
	return nil
}

// addDefenderExclusion: Защитник Windows часто удаляет winws.exe/WinDivert как «хакерский инструмент»,
// из-за чего обход молча перестаёт работать. Исключение — только для папки ZapretAuto.
func addDefenderExclusion() {
	if err := runHidden("powershell", "-NoProfile", "-NonInteractive", "-Command",
		"Add-MpPreference -ExclusionPath '"+paths.DataDir()+"'"); err != nil {
		logging.Printf("исключение Защитника не добавлено (возможно, стоит другой антивирус): %v", err)
	}
}

func removeDefenderExclusion() {
	_ = runHidden("powershell", "-NoProfile", "-NonInteractive", "-Command",
		"Remove-MpPreference -ExclusionPath '"+paths.DataDir()+"'")
}

// thirdPartyAV — установленные антивирусы, кроме Защитника Windows (по данным Центра безопасности).
func thirdPartyAV() []string {
	cmd := exec.Command("powershell", "-NoProfile", "-NonInteractive", "-Command",
		"Get-CimInstance -Namespace root/SecurityCenter2 -ClassName AntiVirusProduct | ForEach-Object { $_.displayName }")
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow}
	out, err := cmd.Output()
	if err != nil {
		return nil
	}
	var names []string
	for _, l := range strings.Split(string(out), "\n") {
		l = strings.TrimSpace(l)
		if l != "" && !strings.Contains(strings.ToLower(l), "defender") {
			names = append(names, l)
		}
	}
	return names
}

// askThirdPartyAVExclusion: сторонние антивирусы (Касперский, ESET, Dr.Web…) защищают свои настройки
// от изменения программами, поэтому исключение добавить за пользователя нельзя. Показываем
// короткую инструкцию один раз при установке — до того, как zapret будет скачан, — и кладём путь в буфер обмена.
func askThirdPartyAVExclusion() {
	avs := thirdPartyAV()
	if len(avs) == 0 {
		return
	}
	logging.Printf("найден антивирус: %s", strings.Join(avs, ", "))
	_ = runHidden("powershell", "-NoProfile", "-NonInteractive", "-Command", "Set-Clipboard -Value '"+paths.DataDir()+"'")

	steps := "Откройте антивирус → Настройки → Исключения → Добавить папку\n" +
		"и вставьте путь (Ctrl+V)."
	for _, a := range avs {
		if strings.Contains(strings.ToLower(a), "kaspersky") || strings.Contains(strings.ToLower(a), "касперск") {
			steps = "1. Откройте Касперский → ⚙ Настройки → Настройки безопасности.\n" +
				"2. «Исключения и действия при обнаружении объектов» → «Управлять исключениями».\n" +
				"3. «Добавить» → в поле «Файл или папка» нажмите Ctrl+V.\n" +
				"4. Отметьте все компоненты защиты → «Добавить»."
			break
		}
	}
	windowsui.MessageBox("ZapretAuto — один шаг",
		"У вас установлен "+strings.Join(avs, ", ")+".\n"+
			"Он может удалить файлы обхода блокировок, и тогда ничего не заработает.\n\n"+
			"Добавьте папку в исключения (путь уже скопирован):\n"+paths.DataDir()+"\n\n"+
			steps+"\n\nПотом нажмите OK.", false)
}

const uninstallKey = `Software\Microsoft\Windows\CurrentVersion\Uninstall\ZapretAuto`

// registerUninstallEntry добавляет ZapretAuto в «Параметры → Приложения»,
// чтобы удалять его обычной кнопкой «Удалить».
func registerUninstallEntry() {
	k, _, err := registry.CreateKey(registry.LOCAL_MACHINE, uninstallKey, registry.SET_VALUE)
	if err != nil {
		logging.Printf("запись в «Приложения»: %v", err)
		return
	}
	defer k.Close()
	exe := paths.InstalledExe()
	_ = k.SetStringValue("DisplayName", "ZapretAuto — Discord и YouTube без блокировок")
	if err := k.SetStringValue("DisplayVersion", strings.TrimPrefix(buildinfo.Version, "v")); err != nil {
		logging.Printf("запись версии ZapretAuto в «Приложения»: %v", err)
	}
	_ = k.SetStringValue("Publisher", "DemonLibe")
	_ = k.SetStringValue("DisplayIcon", exe)
	_ = k.SetStringValue("InstallLocation", paths.DataDir())
	_ = k.SetStringValue("UninstallString", `"`+exe+`" uninstall`)
	_ = k.SetStringValue("URLInfoAbout", "https://github.com/"+appRepo)
	_ = k.SetDWordValue("NoModify", 1)
	_ = k.SetDWordValue("NoRepair", 1)
	_ = k.SetDWordValue("EstimatedSize", 12*1024)
}

func importNearby(dir string) {
	candidates := []string{dir, filepath.Dir(dir)}
	if matches, _ := filepath.Glob(filepath.Join(dir, "zapret-discord-youtube*")); matches != nil {
		candidates = append(candidates, matches...)
	}
	for _, c := range candidates {
		if ver, err := release.ImportLocalRelease(c); err == nil {
			logging.Printf("взял локальную копию zapret %s из %s", ver, c)
			return
		}
	}
}

func Uninstall() error {
	// Рабочая папка процесса не даёт удалить каталог — уходим из него.
	_ = os.Chdir(os.Getenv("SystemRoot"))

	// Запущенный exe не может удалить сам себя. Если удаление запущено из папки программы
	// (например, из «Параметры → Приложения»), продолжаем из временной копии — тогда папка
	// удаляется целиком сразу.
	if IsInstalledCopy() {
		tmp := filepath.Join(os.TempDir(), "ZapretAuto-uninstall.exe")
		if err := release.CopyFile(paths.InstalledExe(), tmp); err == nil {
			cmd := exec.Command(tmp, "uninstall")
			cmd.Dir = os.Getenv("SystemRoot")
			if err := cmd.Start(); err == nil {
				os.Exit(0)
			}
		}
	}
	m, err := mgr.Connect()
	if err != nil {
		return err
	}
	defer m.Disconnect()
	if s, err := m.OpenService(serviceName); err == nil {
		stopService(s)
		if err := s.Delete(); err != nil {
			s.Close()
			return err
		}
		s.Close()
	}
	killStrayWinws()
	// Закрываем значок в трее и открытые окна программы — иначе их exe не удалить.
	killInstalledInstances()
	setTrayAutorun(false)
	// Драйвер WinDivert выгружаем так же, как "Remove Services" в service.bat.
	for _, name := range []string{"WinDivert", "WinDivert14"} {
		if s, err := m.OpenService(name); err == nil {
			stopService(s)
			_ = s.Delete()
			s.Close()
		}
	}
	time.Sleep(time.Second)
	removeDefenderExclusion()
	restoreTCPTimestamps()
	removeShortcuts()
	_ = registry.DeleteKey(registry.LOCAL_MACHINE, uninstallKey)

	// Удаляем всю папку: версии zapret, настройки, логи и сам exe.
	_ = os.RemoveAll(paths.DataDir())
	if _, err := os.Stat(paths.DataDir()); err == nil {
		// Exe, из которого идёт удаление, сейчас запущен и сам себя стереть не может —
		// дочищает скрытый cmd после выхода программы (и на всякий случай — при перезагрузке).
		deleteAfterExit(paths.DataDir())
		for _, p := range []string{paths.InstalledExe(), paths.DataDir()} {
			if u, err := windows.UTF16PtrFromString(p); err == nil {
				_ = windows.MoveFileEx(u, nil, windows.MOVEFILE_DELAY_UNTIL_REBOOT)
			}
		}
	}
	// Временная копия деинсталлятора удалится при следующей перезагрузке.
	if self, err := os.Executable(); err == nil && !IsInstalledCopy() &&
		strings.EqualFold(filepath.Dir(self), filepath.Clean(os.TempDir())) {
		if u, err := windows.UTF16PtrFromString(self); err == nil {
			_ = windows.MoveFileEx(u, nil, windows.MOVEFILE_DELAY_UNTIL_REBOOT)
		}
	}
	return nil
}

// deleteAfterExit запускает скрытый cmd, который до 10 минут пытается удалить папку,
// пока не завершится процесс, держащий в ней файлы.
func deleteAfterExit(dir string) {
	script := `/d /c for /l %i in (1,1,600) do @(if exist "` + dir + `" (ping -n 2 127.0.0.1 >nul & rmdir /s /q "` + dir + `" 2>nul))`
	cmd := exec.Command(os.Getenv("ComSpec"))
	if cmd.Path == "" {
		cmd = exec.Command("cmd.exe")
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow: true,
		// Только CREATE_NO_WINDOW: со скрытой консолью cmd запущенный им ping тоже не покажет окно
		// (с DETACHED_PROCESS каждый ping открывал бы собственную консоль).
		CreationFlags: createNoWindow,
		CmdLine:       `cmd.exe ` + script,
	}
	cmd.Dir = os.Getenv("SystemRoot")
	_ = cmd.Start()
}

// recordTCPTimestamps запоминает (один раз, до первого запуска службы), были ли включены
// TCP timestamps, чтобы при удалении вернуть как было.
func recordTCPTimestamps() {
	k, _, err := registry.CreateKey(registry.LOCAL_MACHINE, uninstallKey, registry.QUERY_VALUE|registry.SET_VALUE)
	if err != nil {
		return
	}
	defer k.Close()
	if _, _, err := k.GetStringValue("TcpTimestampsBefore"); err == nil {
		return
	}
	cmd := exec.Command("powershell", "-NoProfile", "-NonInteractive", "-Command",
		"(Get-NetTCPSetting -SettingName Internet -ErrorAction SilentlyContinue).Timestamps")
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow}
	out, err := cmd.Output()
	v := strings.TrimSpace(string(out))
	if err != nil || (v != "Enabled" && v != "Disabled") {
		v = "Unknown"
	}
	_ = k.SetStringValue("TcpTimestampsBefore", v)
}

func restoreTCPTimestamps() {
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, uninstallKey, registry.QUERY_VALUE)
	if err != nil {
		return
	}
	v, _, _ := k.GetStringValue("TcpTimestampsBefore")
	k.Close()
	if v == "Disabled" {
		_ = runHidden("netsh", "interface", "tcp", "set", "global", "timestamps=disabled")
	}
}

func stopService(s *mgr.Service) {
	st, err := s.Control(svc.Stop)
	if err != nil {
		return
	}
	for i := 0; i < 60 && st.State != svc.Stopped; i++ {
		time.Sleep(500 * time.Millisecond)
		if st, err = s.Query(); err != nil {
			return
		}
	}
}

func waitServiceGone(m *mgr.Mgr, name string) {
	for i := 0; i < 20; i++ {
		s, err := m.OpenService(name)
		if err != nil {
			return
		}
		s.Close()
		time.Sleep(500 * time.Millisecond)
	}
}

func sendControl(c svc.Cmd) error {
	m, err := mgr.Connect()
	if err != nil {
		return err
	}
	defer m.Disconnect()
	s, err := m.OpenService(serviceName)
	if err != nil {
		return errors.New("служба ZapretAuto не установлена")
	}
	defer s.Close()
	_, err = s.Control(c)
	return err
}

func ForceUpdateCheck() {
	windowsui.AttachConsole()
	if err := sendControl(ctlUpdate); err != nil {
		fmt.Println("Ошибка:", err)
		return
	}
	fmt.Println("Проверка обновлений запущена, результат — в", paths.LogPath())
}

func SelectStrategy() {
	windowsui.AttachConsole()
	if err := sendControl(ctlSelect); err != nil {
		fmt.Println("Ошибка:", err)
		return
	}
	fmt.Println("Автоподбор стратегии запущен (до пары минут), результат — в", paths.LogPath())
}

func PrintStatus() {
	windowsui.AttachConsole()
	st := settings.LoadState()
	cfg := settings.LoadConfig()
	state := "не работает / не установлена"
	if serviceRunning() {
		state = "работает"
	}
	strategy := st.Strategy
	if cfg.Strategy != "" {
		strategy = cfg.Strategy + " (задана в config.json)"
	}
	fmt.Printf("\nZapretAuto %s\nСлужба: %s\nВерсия zapret:     %s\nСтратегия:         %s\nПоследняя проверка обновлений: %s\nПапка:             %s\n",
		buildinfo.Version, state, st.Version, strategy, st.LastCheck.Format("2006-01-02 15:04"), paths.DataDir())
}

const (
	serviceName = "ZapretAuto"
	displayName = "Zapret Auto (DPI bypass)"
	description = "Автоматически обновляемый zapret-discord-youtube: обход DPI для Discord и YouTube"
)

// installFromUI ставит программу: сразу, если уже есть права администратора, иначе через UAC.
func InstallInteractive() error {
	if windowsui.IsAdmin() {
		return Install()
	}
	return RunElevatedWait("install")
}

func IsInstalledCopy() bool {
	self, _ := os.Executable()
	return strings.EqualFold(filepath.Clean(self), filepath.Clean(paths.InstalledExe()))
}

// installedVersion — версия установленного ZapretAuto (из «Приложений»), "" если не установлен.
func InstalledVersion() string {
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, uninstallKey, registry.QUERY_VALUE)
	if err != nil {
		return ""
	}
	defer k.Close()
	v, _, _ := k.GetStringValue("DisplayVersion")
	return v
}

// LocalEngine owns the engine mutex until WinDivert has been unloaded.
type LocalEngine struct {
	eng        *Engine
	stop, done chan struct{}
}

func StartLocal() (*LocalEngine, error) {
	h, err := reserveEngine()
	if err != nil {
		return nil, err
	}
	l := &LocalEngine{newEngine(), make(chan struct{}), make(chan struct{})}
	go func() { l.eng.Run(l.stop); windows.CloseHandle(h); close(l.done) }()
	return l, nil
}
func (l *LocalEngine) Stop() { close(l.stop); <-l.done }
func (l *LocalEngine) Request(selectStrategy bool) {
	if selectStrategy {
		l.eng.request(reqSelect)
	} else {
		l.eng.request(reqUpdate)
	}
}
