//go:build windows

package desktop

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/lxn/walk"
	. "github.com/lxn/walk/declarative"
	"github.com/lxn/win"
	"golang.org/x/sys/windows"

	"zapretauto/internal/entities/release"
	"zapretauto/internal/entities/settings"
	"zapretauto/internal/features/service"
	"zapretauto/internal/shared/buildinfo"
	"zapretauto/internal/shared/paths"
	"zapretauto/internal/shared/windowsui"
)

const windowTitle = "ZapretAuto"

var (
	colorSurface = walk.RGB(20, 25, 35)
	colorText    = walk.RGB(245, 248, 252)
	colorOK      = walk.RGB(39, 233, 161)
	colorOff     = walk.RGB(192, 201, 214)
	colorBusy    = walk.RGB(255, 195, 110)
	colorMuted   = walk.RGB(178, 189, 205)
)

type appWindow struct {
	panel      *panel
	mw         *walk.MainWindow
	status     *walk.Label
	detail     *walk.TextLabel
	info       *walk.Label
	updates    *walk.TextLabel
	appUpdates *walk.TextLabel
	toggle     *walk.PushButton
	autostart  *walk.CheckBox
	busy       bool

	tray          *walk.NotifyIcon
	trayRunning   bool
	trayStatus    string
	trayColor     walk.Color
	iconOn        *walk.Icon
	iconOff       *walk.Icon
	quitting      bool
	restart       bool
	restartHidden bool
	sawIdle       bool // видели «не работает» — значит, запуск идёт при открытом окне
	okTicks       int  // сколько обновлений подряд обход работает
	hintShown     bool
	bounds        walk.Rectangle
}

// runGUI показывает окно программы со значком в трее. hidden — запуск сразу в трей (автозагрузка).
// Второй экземпляр не запускается — показывается уже открытое окно.
func Run(hidden bool) {
	name, _ := windows.UTF16PtrFromString("Local\\ZapretAutoWindow")
	mutex, err := windows.CreateMutex(nil, false, name)
	if err == windows.ERROR_ALREADY_EXISTS {
		if mutex != 0 {
			windows.CloseHandle(mutex)
		}
		if hidden {
			return
		}
		title, _ := windows.UTF16PtrFromString(windowTitle)
		if h := win.FindWindow(nil, title); h != 0 {
			win.ShowWindow(h, win.SW_SHOW)
			win.ShowWindow(h, win.SW_RESTORE)
			win.SetForegroundWindow(h)
		}
		return
	}

	if err != nil {
		windowsui.MessageBox(windowTitle, "Не удалось открыть окно: "+err.Error(), true)
		return
	}
	restart, restartHidden := runAlpha(hidden)
	// Release the per-session instance guard before the new interface starts.
	windows.CloseHandle(mutex)
	if restart {
		var args []string
		if restartHidden {
			args = append(args, "tray-reload")
		}
		cmd := exec.Command(paths.InstalledExe(), args...)
		cmd.Dir = os.Getenv("SystemRoot")
		if err := cmd.Start(); err != nil {
			windowsui.MessageBox(windowTitle, "Откройте ZapretAuto заново: "+err.Error(), true)
		} else {
			_ = cmd.Process.Release()
		}
	}
}

func runWindow(hidden bool) (restart, restartHidden bool) {
	a := &appWindow{trayStatus: "Запускается…", trayColor: colorMuted}
	var updateButton, logButton, uninstallButton, exitButton, diagnosticsButton *walk.PushButton
	icon, _ := walk.NewIconFromResourceWithSize("APP", walk.Size{Width: 64, Height: 64})
	smallIcon, _ := walk.NewIconFromResource("APP")
	a.iconOn = smallIcon
	a.iconOff, _ = walk.NewIconFromResource("OFF")

	err := MainWindow{
		AssignTo:   &a.mw,
		Title:      windowTitle,
		Background: SolidColorBrush{Color: colorSurface},
		Icon:       smallIcon,
		Visible:    !hidden,
		Size:       Size{Width: 500, Height: 442},
		MinSize:    Size{Width: 500, Height: 442},
		MaxSize:    Size{Width: 500, Height: 442},
		Font:       Font{Family: "Segoe UI", PointSize: 10},
		Layout:     VBox{Margins: Margins{Left: 22, Top: 16, Right: 22, Bottom: 12}, Spacing: 8},
		Children: []Widget{
			Composite{
				Layout: HBox{MarginsZero: true, Spacing: 14},
				Children: []Widget{
					ImageView{Image: icon, MinSize: Size{Width: 48, Height: 48}, MaxSize: Size{Width: 48, Height: 48}, Mode: ImageViewModeZoom},
					Label{Text: "ZapretAuto", TextColor: colorText, Font: Font{Family: "Segoe UI", PointSize: 16, Bold: true}, Alignment: AlignHNearVCenter},
					HSpacer{},
				},
			},
			VSpacer{Size: 6},
			Label{AssignTo: &a.status, Font: Font{Family: "Segoe UI", PointSize: 22, Bold: true}},
			TextLabel{AssignTo: &a.appUpdates, TextColor: colorMuted, MinSize: Size{Height: 20}},
			TextLabel{AssignTo: &a.updates, TextColor: colorMuted, MinSize: Size{Height: 27}},
			Label{AssignTo: &a.info, TextColor: colorMuted},
			TextLabel{AssignTo: &a.detail, TextColor: colorMuted, MinSize: Size{Height: 22}},
			VSpacer{},
			PushButton{AssignTo: &a.toggle, MinSize: Size{Height: 48}, Font: Font{Family: "Segoe UI", PointSize: 12, Bold: true}, OnClicked: a.onToggle},
			Composite{
				Layout: HBox{MarginsZero: true, Spacing: 6},
				Children: []Widget{
					CheckBox{AssignTo: &a.autostart, MinSize: Size{Width: 22}, MaxSize: Size{Width: 22}, Accessibility: Accessibility{Name: "Запускать при включении компьютера"}, OnClicked: a.onAutostart},
					Label{Text: "Запускать при включении компьютера", TextColor: colorText, Alignment: AlignHNearVCenter,
						OnMouseUp: func(_, _ int, button walk.MouseButton) {
							if button == walk.LeftButton && a.autostart.Enabled() && !a.busy {
								a.autostart.SetChecked(!a.autostart.Checked())
								a.onAutostart()
							}
						},
					},
					HSpacer{},
				},
			},
			Composite{
				Layout: HBox{MarginsZero: true, Spacing: 10},
				Children: []Widget{
					PushButton{AssignTo: &updateButton, Text: "Обновить", MinSize: Size{Width: 140, Height: 38}, StretchFactor: 1, OnClicked: a.onCheckUpdates},
					PushButton{AssignTo: &logButton, Text: "Журнал", MinSize: Size{Width: 140, Height: 38}, StretchFactor: 1, OnClicked: openLog},
				},
			},
			Composite{
				Layout: HBox{MarginsZero: true},
				Children: []Widget{
					PushButton{AssignTo: &uninstallButton, Text: "Удалить…", OnClicked: a.onUninstall},
					HSpacer{},
					PushButton{AssignTo: &diagnosticsButton, Text: "Скопировать диагностику", OnClicked: a.copyDiagnostics},
					HSpacer{},
					PushButton{AssignTo: &exitButton, Text: "Выход", OnClicked: a.onExit},
				},
			},
		},
	}.Create()
	if err != nil {
		windowsui.MessageBox("ZapretAuto", "Не удалось открыть окно: "+err.Error(), true)
		return false, false
	}

	// Окно фиксированного размера: без «развернуть» и растягивания.
	hwnd := a.mw.Handle()
	style := win.GetWindowLong(hwnd, win.GWL_STYLE)
	win.SetWindowLong(hwnd, win.GWL_STYLE, style&^(win.WS_MAXIMIZEBOX|win.WS_THICKFRAME))

	darkCaption(hwnd)
	styleButton(a.toggle, true, false)
	styleButton(updateButton, false, false)
	styleButton(logButton, false, false)
	styleButton(uninstallButton, false, true)
	styleButton(exitButton, false, true)
	styleButton(diagnosticsButton, false, true)

	a.setupTray()
	// Крестик не закрывает программу, а прячет её в трей: обход работает в службе независимо от окна.
	a.mw.Closing().Attach(func(canceled *bool, _ walk.CloseReason) {
		if a.quitting {
			return
		}
		*canceled = true
		a.hideToTray("ZapretAuto продолжает работать", "Нажмите на значок, чтобы открыть окно.")
	})

	a.refreshStatus()
	// Открыли окно — сразу проверяем обновления, если давно не проверяли.
	// При автозагрузке (hidden) это делает сама служба при старте.
	if !hidden {
		if st := settings.LoadState(); time.Since(st.LastCheck) > 10*time.Minute && service.RequestUpdateCheck() == nil {
			a.showCheckingUpdates()
		}
	}
	stop := make(chan struct{})
	go func() {
		t := time.NewTicker(1500 * time.Millisecond)
		defer t.Stop()
		for {
			select {
			case <-stop:
				return
			case <-t.C:
				a.mw.Synchronize(a.refresh)
			}
		}
	}()
	a.mw.Run()
	close(stop)
	if a.tray != nil {
		a.tray.Dispose()
	}
	return a.restart, a.restartHidden
}

func (a *appWindow) setupTray() {
	ni, err := walk.NewNotifyIcon(a.mw)
	if err != nil {
		return
	}
	a.tray = ni
	_ = ni.SetIcon(a.iconOn)
	_ = ni.SetToolTip(windowTitle)
	ni.MouseDown().Attach(func(_, _ int, button walk.MouseButton) {
		if button == walk.LeftButton {
			a.showWindow()
		}
	})

	ni.MouseUp().Attach(func(_, _ int, button walk.MouseButton) {
		if button == walk.RightButton {
			a.showTrayMenu()
		}
	})
	_ = ni.SetVisible(true)
}

func (a *appWindow) showWindow() {
	a.mw.Show()
	if a.bounds.Width > 0 {
		_ = a.mw.SetBounds(a.bounds)
	}
	h := a.mw.Handle()
	win.ShowWindow(h, win.SW_RESTORE)
	win.SetForegroundWindow(h)
}

// hideToTray прячет окно; подсказку у значка показываем один раз за запуск.
func (a *appWindow) hideToTray(title, text string) {
	if a.mw.Visible() {
		a.bounds = a.mw.Bounds()
	}
	a.mw.Hide()
	if a.tray != nil && !a.hintShown {
		a.hintShown = true
		_ = a.tray.ShowInfo(title, text)
	}
}

// updateTray: цветной значок — обход работает, серый — нет.
func (a *appWindow) updateTray(working, running bool, tip string) {
	if a.tray == nil {
		return
	}
	if working {
		_ = a.tray.SetIcon(a.iconOn)
	} else {
		_ = a.tray.SetIcon(a.iconOff)
	}
	_ = a.tray.SetToolTip(windowTitle + " — " + tip)
	a.trayRunning = running
	a.trayStatus, a.trayColor = "Выключен", colorOff
	if working {
		a.trayStatus, a.trayColor = "Работает", colorOK
	} else if running {
		a.trayStatus, a.trayColor = tip, colorBusy
	}
}

// refresh обновляет окно по состоянию службы и state.json.
func (a *appWindow) refresh() {
	if a.busy || a.quitting {
		return
	}
	installed := service.InstalledVersion()
	if installed != "" && buildinfo.Version != "dev" &&
		release.CompareVersions(installed, strings.TrimPrefix(buildinfo.Version, "v")) > 0 {
		a.restart, a.restartHidden = true, !a.mw.Visible()
		a.quitting = true
		a.mw.Close()
		return
	}
	a.refreshStatus()
}

func (a *appWindow) refreshStatus() {
	info := service.Query()
	st := settings.LoadState()

	a.autostart.SetEnabled(info.Installed)
	a.autostart.SetChecked(info.Autostart)

	switch {
	case !info.Installed:
		a.setStatus("○ Не установлен", colorOff, "Нажмите «Установить», чтобы включить обход блокировок.")
		a.toggle.SetText("Установить")
	case info.State == windows.SERVICE_RUNNING && st.Status == "":
		a.setStatus("● Работает", colorOK, "Проверка доступности прошла. Окно можно закрыть.")
		a.toggle.SetText("Выключить")
	case info.State == windows.SERVICE_RUNNING || info.State == windows.SERVICE_START_PENDING:
		msg := st.Status
		if msg == "" || msg == "Выключен" || info.State == windows.SERVICE_START_PENDING {
			msg = "Запускается…"
		}
		detail := "Это займёт от нескольких секунд до пары минут."
		if msg == service.TargetsUnavailable {
			detail = ""
		} else if strings.Contains(msg, "архив") || strings.Contains(msg, "Архив") {
			detail = "Скачанный архив не удалось распаковать или в нём нет нужных файлов."
		} else if strings.Contains(msg, "запустить") || strings.Contains(msg, "стратегии") {
			detail = "Проверьте журнал запуска движка."
		} else if strings.HasPrefix(msg, "Не ") {
			detail = "Откройте журнал, чтобы увидеть ошибку загрузки."
		}
		a.setStatus("◌ "+msg, colorBusy, detail)
		a.toggle.SetText("Выключить")
	case info.State == windows.SERVICE_STOP_PENDING:
		a.setStatus("◌ Выключается…", colorBusy, "")
		a.toggle.SetText("Включить")
	default:
		a.setStatus("○ Выключен", colorOff, "Обход блокировок не работает. Нажмите «Включить».")
		a.toggle.SetText("Включить")
	}

	working := info.State == windows.SERVICE_RUNNING && st.Status == ""
	running := info.State == windows.SERVICE_RUNNING || info.State == windows.SERVICE_START_PENDING
	tip := "выключен"
	switch {
	case working:
		tip = "работает"
	case running:
		tip = strings.TrimSuffix(st.Status, "…")
		if tip == "" || tip == "Выключен" {
			tip = "запускается"
		}
	}
	a.updateTray(working, running, tip)
	// После успешного запуска и проверки (и если обход держится несколько секунд) окно само уходит в трей.
	if working {
		a.okTicks++
	} else {
		a.okTicks, a.sawIdle = 0, true
	}
	if a.sawIdle && a.okTicks == 3 && a.mw.Visible() {
		a.sawIdle = false
		a.hideToTray("ZapretAuto работает ✔", "Проверка доступности прошла. Нажмите на значок, чтобы открыть окно.")
	}

	a.info.SetText("")
	if st.Strategy != "" {
		a.info.SetText("Стратегия: " + st.Strategy)
	}
	app, engine := updateSummaries(st)
	a.appUpdates.SetText(app)
	a.updates.SetText(engine)
}

func updateSummaries(st settings.State) (string, string) {
	appStatus := st.AppCheckResult
	if appStatus == "" {
		appStatus = "ещё не проверялась"
	}
	version := st.Version
	if version == "" {
		version = "не установлен"
	}
	return "ZapretAuto " + buildinfo.Version + " · " + appStatus,
		"Движок zapret: " + version + " · " + updatesLine(st)
}

func (a *appWindow) copyDiagnostics() {
	info := service.Query()
	st := settings.LoadState()
	app, engine := updateSummaries(st)
	report := fmt.Sprintf("%s\r\n%s\r\nСтатус: %s\r\nСтратегия: %s\r\nАвтозапуск: %t",
		app, engine, a.status.Text(), st.Strategy, info.Autostart)
	if err := walk.Clipboard().SetText(report); err != nil {
		walk.MsgBox(a.mw, windowTitle, "Не удалось скопировать диагностику: "+err.Error(), walk.MsgBoxIconError)
		return
	}
	walk.MsgBox(a.mw, windowTitle, "Диагностика скопирована.", walk.MsgBoxIconInformation)
}

// updatesLine — когда проверялись обновления и что нашли.
func updatesLine(st settings.State) string {
	if st.LastCheck.IsZero() {
		if st.CheckResult != "" {
			return st.CheckResult
		}
		return "ещё не проверялся"
	}
	t := st.LastCheck.Local()
	now := time.Now()
	when := t.Format("02.01 в 15:04")
	switch {
	case t.YearDay() == now.YearDay() && t.Year() == now.Year():
		when = t.Format("сегодня в 15:04")
	case t.YearDay() == now.AddDate(0, 0, -1).YearDay() && t.Year() == now.AddDate(0, 0, -1).Year():
		when = t.Format("вчера в 15:04")
	}
	switch st.CheckResult {
	case "":
		return "Обновления проверены " + when
	case "проверяю…":
		return "Проверяю обновления…"
	case "обновляю программу…":
		return "ожидает завершения обновления программы"
	}
	return "Обновления проверены " + when + ": " + st.CheckResult
}

func (a *appWindow) onCheckUpdates() {
	if a.panel != nil {
		a.panel.action("update", "")
		return
	}
	if err := service.RequestUpdateCheck(); err != nil {
		walk.MsgBox(a.mw, "ZapretAuto", err.Error(), walk.MsgBoxIconInformation)
		return
	}
	a.showCheckingUpdates()
}

func (a *appWindow) showCheckingUpdates() {
	a.appUpdates.SetText("ZapretAuto " + buildinfo.Version + " · проверяю…")
	a.updates.SetText("Движок zapret · ожидает проверки…")
}

func (a *appWindow) setStatus(text string, color walk.Color, detail string) {
	a.status.SetText(text)
	a.status.SetTextColor(color)
	a.detail.SetText(detail)
}

// runBusy выполняет действие в фоне, блокируя кнопки, и затем обновляет окно.
func (a *appWindow) runBusy(label string, fn func() error) {
	a.busy = true
	a.toggle.SetEnabled(false)
	a.autostart.SetEnabled(false)
	a.setStatus("◌ "+label, colorBusy, "")
	go func() {
		err := fn()
		a.mw.Synchronize(func() {
			a.busy = false
			a.toggle.SetEnabled(true)
			a.refresh()
			if err != nil && err != service.ErrCancelled {
				walk.MsgBox(a.mw, "ZapretAuto", err.Error(), walk.MsgBoxIconError)
			}
		})
	}()
}

func (a *appWindow) onToggle() {
	if a.panel != nil {
		a.panel.action("power", "")
		return
	}
	info := service.Query()
	switch {
	case !info.Installed:
		a.runBusy("Устанавливаю…", service.InstallInteractive)
	case info.State == windows.SERVICE_RUNNING || info.State == windows.SERVICE_START_PENDING:
		a.runBusy("Выключаю…", func() error {
			if err := service.Stop(); err != nil {
				return fmt.Errorf("не удалось выключить: %w", err)
			}
			waitState(windows.SERVICE_STOPPED, 30*time.Second)
			return nil
		})
	default:
		a.runBusy("Включаю…", func() error {
			if err := service.Start(); err != nil {
				return fmt.Errorf("не удалось включить: %w", err)
			}
			waitState(windows.SERVICE_RUNNING, 15*time.Second)
			return nil
		})
	}
}

// onExit полностью закрывает программу: выключает обход (служба сама завершает winws.exe
// и выгружает WinDivert), затем убирает значок из трея и закрывает окно.
func (a *appWindow) onExit() {
	if a.panel != nil {
		a.panel.action("exit", "")
		return
	}
	a.showWindow()
	a.runBusy("Выключаю и закрываю…", func() error {
		if service.Query().State != windows.SERVICE_STOPPED {
			if err := service.Stop(); err == service.ErrCancelled {
				return err // отказались от запроса прав — ничего не закрываем
			} else if err != nil {
				return fmt.Errorf("не удалось выключить обход: %w", err)
			}
			waitState(windows.SERVICE_STOPPED, 30*time.Second)
		}
		a.mw.Synchronize(func() {
			a.quitting = true
			a.mw.Close()
		})
		return nil
	})
}

func (a *appWindow) onAutostart() {
	on := a.autostart.Checked()
	a.runBusy("Сохраняю…", func() error { return service.SetAutostartInteractive(on) })
}

func (a *appWindow) onUninstall() {
	if walk.MsgBox(a.mw, "Удалить ZapretAuto?",
		"Обход блокировок будет выключен, а программа и все её файлы — удалены.",
		walk.MsgBoxYesNo|walk.MsgBoxIconQuestion) != walk.DlgCmdYes {
		return
	}
	a.runBusy("Удаляю…", func() error {
		err := service.RunElevatedWait("uninstall")
		if err == nil {
			a.mw.Synchronize(func() {
				a.quitting = true
				a.mw.Close()
			})
		}
		return err
	})
}

func waitState(want uint32, timeout time.Duration) {
	for end := time.Now().Add(timeout); time.Now().Before(end); time.Sleep(300 * time.Millisecond) {
		if service.Query().State == want {
			return
		}
	}
}

func openLog() {
	_ = exec.Command("notepad.exe", paths.LogPath()).Start()
}
