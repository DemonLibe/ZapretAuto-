package desktop

import (
	"crypto/rand"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/jchv/go-webview2/pkg/edge"
	"github.com/jchv/go-webview2/webviewloader"
	"github.com/lxn/walk"
	. "github.com/lxn/walk/declarative"
	"golang.org/x/sys/windows"
	"zapretauto/internal/entities/release"
	"zapretauto/internal/entities/settings"
	"zapretauto/internal/features/service"
	"zapretauto/internal/features/vpn"
	"zapretauto/internal/shared/buildinfo"
	"zapretauto/internal/shared/paths"
	"zapretauto/internal/shared/windowsui"
)

//go:embed alpha.html
var page string

type preferences struct {
	Theme, Accent, Profile string
	NoGlow, NoMotion       bool
}
type measurement struct {
	At     string
	Values []string
}
type panel struct {
	*appWindow
	web       *edge.Chromium
	prefs     preferences
	prefsFile string
	profiles  []vpn.Profile
	mode      string
	tunnel    *vpn.Session
	local     *service.LocalEngine
	results   map[string]measurement
}

func portable() bool { return paths.PortableDir != "" }

func runAlpha(hidden bool) (bool, bool) {
	if version, err := webviewloader.GetInstalledVersion(); err != nil || version == "" {
		if !portable() {
			return runWindow(hidden)
		}
		windowsui.MessageBox(windowTitle, "Установите Microsoft Edge WebView2 Runtime.", true)
		return false, false
	}
	a := &appWindow{trayStatus: "Запускается…", trayColor: colorMuted}
	a.iconOn, _ = walk.NewIconFromResource("APP")
	a.iconOff, _ = walk.NewIconFromResource("OFF")
	var host *walk.Composite
	err := MainWindow{AssignTo: &a.mw, Title: windowTitle, Icon: a.iconOn, Visible: !hidden, Background: SolidColorBrush{Color: colorSurface}, Size: Size{Width: 980, Height: 740}, MinSize: Size{Width: 700, Height: 540}, Layout: VBox{MarginsZero: true}, Children: []Widget{Composite{AssignTo: &host, Layout: VBox{MarginsZero: true}, Children: []Widget{VSpacer{}, HSpacer{}}}}}.Create()
	if err != nil {
		windowsui.MessageBox(windowTitle, err.Error(), true)
		return false, false
	}
	darkCaption(a.mw.Handle())
	dir, _ := windows.KnownFolderPath(windows.FOLDERID_LocalAppData, 0)
	dir = filepath.Join(dir, "ZapretAuto")
	if portable() {
		dir = paths.DataDir()
	}
	p := &panel{appWindow: a, web: edge.NewChromium(), mode: "Zapret", prefsFile: filepath.Join(dir, "appearance.json"), profiles: vpn.List(), results: map[string]measurement{}}
	a.panel = p
	if b, err := os.ReadFile(p.prefsFile); err == nil {
		json.Unmarshal(b, &p.prefs)
	}
	p.web.DataPath = filepath.Join(dir, "WebView")
	token := rand.Text()
	p.web.MessageCallback = func(msg string) {
		var m struct{ Token, Action, Value string }
		if json.Unmarshal([]byte(msg), &m) == nil && m.Token == token {
			a.mw.Synchronize(func() { p.action(m.Action, m.Value) })
		}
	}
	if !p.web.Embed(uintptr(host.Handle())) {
		windowsui.MessageBox(windowTitle, "Ошибка WebView2", true)
		a.mw.Dispose()
		return false, false
	}
	if s, e := p.web.GetSettings(); e == nil {
		s.PutAreDevToolsEnabled(false)
		s.PutAreDefaultContextMenusEnabled(false)
	}
	host.SizeChanged().Attach(p.web.Resize)
	p.web.Resize()
	p.web.NavigateToString(strings.ReplaceAll(page, "__TOKEN__", token))
	a.setupTray()
	a.mw.Closing().Attach(func(cancel *bool, _ walk.CloseReason) {
		if a.quitting {
			return
		}
		*cancel = true
		if a.tray == nil {
			a.onExit()
		} else {
			a.hideToTray("ZapretAuto", "Нажмите на значок, чтобы открыть окно.")
		}
	})
	done := make(chan struct{})
	go func() {
		tick := time.NewTicker(2 * time.Second)
		defer tick.Stop()
		for {
			select {
			case <-done:
				return
			case <-tick.C:
				a.mw.Synchronize(p.refresh)
			}
		}
	}()
	a.mw.Run()
	close(done)
	if a.tray != nil {
		a.tray.Dispose()
	}
	return a.restart, a.restartHidden
}

func (p *panel) running() bool {
	if portable() {
		return p.local != nil
	}
	return service.Query().State == windows.SERVICE_RUNNING
}
func (p *panel) refresh() {
	if p.busy || p.quitting {
		return
	}
	if p.tunnel != nil && p.tunnel.Ended() {
		p.tunnel.Stop()
		p.tunnel = nil
		p.notice("Процесс VPN завершился")
	}
	if installed := service.InstalledVersion(); !portable() && installed != "" && p.tunnel == nil && buildinfo.Version != "dev" && release.CompareVersions(installed, strings.TrimPrefix(buildinfo.Version, "v")) > 0 {
		p.restart, p.restartHidden, p.quitting = true, !p.mw.Visible(), true
		p.mw.Close()
		return
	}
	st := settings.LoadState()
	running := p.running()
	if running {
		p.mode = "Zapret"
	}
	status := "Выключен"
	if running {
		status = st.Status
		if status == "" {
			status = "Zapret работает"
		}
	}
	if p.tunnel != nil {
		running = true
		status = "VPN запущен"
		p.mode = "VPN"
	}
	p.updateTray(running && (p.tunnel != nil || st.Status == ""), running, status)
	if len([]rune(status)) > 32 {
		p.trayStatus = "Zapret · проверка"
	} else {
		p.trayStatus = status
	}
	app, engine := updateSummaries(st)
	data, _ := json.Marshal(map[string]any{"version": buildinfo.Version, "mode": p.mode, "status": status, "running": running, "strategy": st.Strategy, "prefs": p.prefs, "profiles": p.profiles, "app": app, "engine": engine, "portable": portable(), "tray": !portable() && service.TrayEnabled(), "auto": !portable() && service.Query().Autostart, "tests": p.results})
	p.web.Eval("window.render?.(" + string(data) + ")")
}
func (p *panel) notice(msg string) {
	b, _ := json.Marshal(msg)
	p.web.Eval("window.notice?.(" + string(b) + ")")
}
func (p *panel) save() error {
	b, _ := json.Marshal(p.prefs)
	return os.WriteFile(p.prefsFile, b, 0600)
}

func (p *panel) action(action, value string) {
	if p.busy || p.quitting {
		return
	}
	switch action {
	case "ready":
		p.refresh()
		return
	case "log":
		openLog()
		return
	case "copy":
		st := settings.LoadState()
		app, engine := updateSummaries(st)
		if err := walk.Clipboard().SetText(fmt.Sprintf("%s\r\n%s\r\n%s\r\nСтратегия: %s", app, engine, p.trayStatus, st.Strategy)); err == nil {
			p.notice("Диагностика скопирована")
		}
		return
	case "clipboard":
		var err error
		value, err = walk.Clipboard().Text()
		if err != nil || value == "" {
			p.notice("В буфере нет текста")
			return
		}
	case "file":
		d := walk.FileDialog{Title: "Импорт профиля", Filter: "VPN (*.conf;*.txt)|*.conf;*.txt"}
		if ok, _ := d.ShowOpen(p.mw); !ok {
			return
		}
		fi, err := os.Stat(d.FilePath)
		if err != nil || fi.Size() > 512<<10 {
			p.notice("Недопустимый размер файла")
			return
		}
		b, err := os.ReadFile(d.FilePath)
		if err != nil {
			p.notice("Не удалось прочитать файл")
			return
		}
		value = string(b)
	case "power":
		if p.mode == "VPN" && p.tunnel == nil {
			for _, profile := range p.profiles {
				if profile.ID == p.prefs.Profile && profile.Plain && !windowsui.AskYesNo(windowTitle, "VLESS без TLS не шифрует соединение с сервером. Продолжить?") {
					return
				}
			}
		}
	}
	p.busy = true
	p.web.Eval("window.pending?.(true)")
	go func() {
		err := p.perform(action, value)
		p.mw.Synchronize(func() {
			p.busy = false
			p.web.Eval("window.pending?.(false)")
			if err != nil {
				p.notice(err.Error())
			} else if action == "exit" {
				p.quitting = true
				p.mw.Close()
				return
			} else if action == "update" || action == "select" {
				p.notice("Запрос передан движку")
			}
			p.refresh()
		})
	}()
}

func (p *panel) stop() error {
	if p.tunnel != nil {
		p.tunnel.Stop()
		p.tunnel = nil
	}
	if portable() {
		if p.local != nil {
			p.local.Stop()
			p.local = nil
		}
		return nil
	}
	if p.running() {
		if err := service.Stop(); err != nil {
			return err
		}
		waitState(windows.SERVICE_STOPPED, 30*time.Second)
		if service.Query().State != windows.SERVICE_STOPPED {
			return errors.New("служба ещё не остановлена")
		}
	}
	return nil
}
func (p *panel) perform(action, value string) error {
	switch action {
	case "exit":
		return p.stop()
	case "power":
		if p.running() || p.tunnel != nil {
			return p.stop()
		}
		if p.mode == "VPN" {
			if service.Query().Installed && service.Query().State != windows.SERVICE_STOPPED {
				return errors.New("сначала остановите службу ZapretAuto")
			}
			if p.prefs.Profile == "" {
				return errors.New("выберите профиль во вкладке VPN")
			}
			s, err := vpn.Start(p.prefs.Profile)
			p.tunnel = s
			return err
		}
		if vpn.Connected() {
			return errors.New("сначала отключите VPN")
		}
		if portable() {
			l, err := service.StartLocal()
			p.local = l
			return err
		}
		if err := service.Start(); err != nil {
			return err
		}
		waitState(windows.SERVICE_RUNNING, 15*time.Second)
		if !p.running() {
			return errors.New("служба не запустилась")
		}
	case "mode":
		if value != "VPN" && value != "Zapret" {
			return nil
		}
		if value != p.mode {
			if err := p.stop(); err != nil {
				return err
			}
			p.mode = value
		}
	case "clipboard", "file", "delete", "choose":
		if p.tunnel != nil {
			return errors.New("сначала выключите VPN")
		}
		switch action {
		case "delete":
			if err := vpn.Delete(value); err != nil {
				return err
			}
			delete(p.results, value)
			if p.prefs.Profile == value {
				p.prefs.Profile = ""
			}
		case "choose":
			p.prefs.Profile = value
		default:
			id, err := vpn.Import(value)
			if err != nil {
				return err
			}
			p.prefs.Profile = id
		}
		p.profiles = vpn.List()
		return p.save()
	case "appearance":
		var pref preferences
		if err := json.Unmarshal([]byte(value), &pref); err != nil {
			return err
		}
		pref.Profile = p.prefs.Profile
		p.prefs = pref
		return p.save()
	case "tray":
		if !portable() && (value == "on" || value == "off") {
			return service.RunElevatedWait("tray-setting " + value)
		}
	case "auto":
		if !portable() {
			return service.SetAutostartInteractive(value == "on")
		}
	case "probe":
		if portable() && service.Query().State == windows.SERVICE_RUNNING {
			return errors.New("остановите установленную службу перед проверкой Portable")
		}
		key := "direct"
		if p.running() {
			key = "Zapret"
		} else if p.tunnel != nil {
			key = p.prefs.Profile
		}
		results := vpn.Probe()
		if (p.tunnel != nil && p.tunnel.Ended()) || p.running() != (key == "Zapret") {
			return errors.New("режим изменился во время проверки")
		}
		p.results[key] = measurement{time.Now().Format("15:04:05"), results}
	case "select", "update":
		if portable() {
			if p.local == nil {
				return errors.New("сначала включите Zapret")
			}
			p.local.Request(action == "select")
			return nil
		}
		if action == "select" {
			return service.RequestSelection()
		}
		return service.RequestUpdateCheck()
	}
	return nil
}
