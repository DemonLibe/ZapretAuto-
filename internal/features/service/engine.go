//go:build windows

package service

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/svc/mgr"

	"zapretauto/internal/entities/release"
	"zapretauto/internal/entities/settings"
	"zapretauto/internal/shared/buildinfo"
	"zapretauto/internal/shared/logging"
	"zapretauto/internal/shared/paths"
)

const createNoWindow = 0x08000000

type request int

const (
	reqUpdate request = iota
	reqSelect
)

// Engine держит winws.exe запущенным, обновляет zapret и подбирает стратегию.
type Engine struct {
	cfg     settings.Config
	st      settings.State
	cmd     *exec.Cmd
	job     windows.Handle
	exited  chan error
	reqs    chan request
	stop    <-chan struct{}
	started time.Time
}

// request ставит запрос в очередь, не блокируя обработчик службы (лишние повторы отбрасываются).
func (e *Engine) request(r request) {
	select {
	case e.reqs <- r:
	default:
	}
}

func newEngine() *Engine {
	return &Engine{reqs: make(chan request, 4)}
}

// Run работает, пока не закрыт канал stop.
func (e *Engine) Run(stop <-chan struct{}) {
	e.stop = stop
	e.cfg = settings.LoadConfig()
	e.st = settings.LoadState()
	if strings.HasPrefix(e.st.AppCheckResult, "перезапуск для ") {
		if e.st.AppCheckResult == "перезапуск для "+buildinfo.Version {
			e.st.AppCheckResult = "запущена новая версия"
		} else {
			e.st.AppCheckResult = "запущена предыдущая версия"
		}
	}
	logging.Printf("ZapretAuto запущен (версия zapret: %q, стратегия: %q)", e.st.Version, e.st.Strategy)
	defer unloadWinDivert() // выполняется последним — когда winws.exe уже закрыт
	defer e.stopWinws()
	defer e.setStatus("Выключен")

	if paths.PortableDir == "" {
		enableTCPTimestamps()
	}
	e.setStatus("Запускается…")

	// 1. Убедиться, что zapret скачан.
	for wait := time.Minute; !e.ensureRelease(); wait = min(wait*2, 30*time.Minute) {
		logging.Printf("релиз zapret ещё не подготовлен, повтор через %v", wait)
		started, result := selfUpdate()
		e.st.AppCheckResult = result
		settings.SaveState(e.st)
		if started {
			return
		}
		select {
		case <-stop:
			return
		case <-time.After(wait):
		}
	}

	// 2. Сначала запускаем обход — Discord и YouTube заработают без задержки.
	if e.cmd == nil {
		e.startBest()
	}

	// 3. При каждом запуске проверяем обновления (если только что не проверяли,
	// например сразу после первой установки). Обновление само перезапустит обход.
	if time.Now().Round(0).Sub(e.st.LastCheck.Round(0)) > 10*time.Minute {
		e.checkUpdate()
	}

	// Раз в 15 минут смотрим, не пора ли проверить обновления. Сам интервал считаем по часам
	// компьютера, а не таймером: таймер Windows не идёт, пока компьютер спит.
	updateTick := time.NewTicker(15 * time.Minute)
	defer updateTick.Stop()
	healthEvery := time.Duration(e.cfg.HealthIntervalMinutes) * time.Minute
	if healthEvery <= 0 {
		healthEvery = 24 * 365 * time.Hour
	}
	healthTick := time.NewTicker(healthEvery)
	defer healthTick.Stop()

	retryTick := time.NewTicker(time.Minute)
	defer retryTick.Stop()

	crashes, badChecks := 0, 0
	for {
		select {
		case <-stop:
			logging.Printf("остановка")
			return

		case err := <-e.exited:
			e.cmd, e.exited = nil, nil
			if time.Since(e.started) > 5*time.Minute {
				crashes = 0
			}
			logging.Printf("winws.exe завершился: %v", err)
			crashes = e.restartAfterFailure(crashes, stop)

		case <-retryTick.C:
			// Стратегия не запустилась (например, конфликт WinDivert) — пробуем снова.
			if e.cmd == nil {
				crashes = e.restartAfterFailure(crashes, stop)
			}

		case <-updateTick.C:
			if e.updateDue() {
				e.checkUpdate()
			}

		case <-healthTick.C:
			if e.cmd == nil {
				continue
			}
			ok := score(e.cfg.CheckTargets)
			if ok*2 >= len(e.cfg.CheckTargets) {
				badChecks = 0
				if e.st.Status == TargetsUnavailable {
					e.setStatus("")
				}
				continue
			}
			e.setStatus(TargetsUnavailable)
			if !internetUp(e.cfg.ControlTarget) {
				logging.Printf("проверка: нет интернета, стратегию не трогаю")
				continue
			}
			badChecks++
			logging.Printf("проверка: открылось %d из %d сайтов (плохих проверок подряд: %d)", ok, len(e.cfg.CheckTargets), badChecks)
			if badChecks >= 2 && e.cfg.AutoSelect && e.cfg.Strategy == "" {
				badChecks = 0
				e.autoselect()
			}

		case r := <-e.reqs:
			switch r {
			case reqUpdate:
				e.checkUpdate()
			case reqSelect:
				e.autoselect()
			}
		}
	}
}

// restartAfterFailure перезапускает winws с нарастающей паузой; после 3 неудач подряд
// на только что обновлённой версии откатывается на предыдущую.
func (e *Engine) restartAfterFailure(crashes int, stop <-chan struct{}) int {
	crashes++
	if crashes == 3 && e.st.PrevVersion != "" && release.IsValidRelease(paths.ReleaseDir(e.st.PrevVersion)) {
		logging.Printf("версия %s не запускается — откат на %s", e.st.Version, e.st.PrevVersion)
		e.st.RejectedVersion = e.st.Version
		e.st.Version, e.st.PrevVersion = e.st.PrevVersion, ""
		e.st.CheckResult = "откат на zapret " + e.st.Version
		settings.SaveState(e.st)
	}
	wait := time.Duration(crashes*crashes) * 5 * time.Second
	if wait > 10*time.Minute {
		wait = 10 * time.Minute
	}
	logging.Printf("перезапуск #%d через %v", crashes, wait)
	if crashes >= 3 {
		e.setStatus("Не получается запустить обход")
	} else {
		e.setStatus("Перезапуск после сбоя…")
	}
	select {
	case <-stop:
		return crashes
	case <-time.After(wait):
	}
	e.startCurrent()
	return crashes
}

// alive — работает ли winws.exe прямо сейчас.
func (e *Engine) alive() bool {
	if e.cmd == nil {
		return false
	}
	select {
	case err := <-e.exited:
		e.exited <- err // вернуть, чтобы основной цикл тоже увидел завершение
		return false
	default:
		return true
	}
}

// setStatus сообщает окну программы, чем служба занята ("" — обход работает).
func (e *Engine) setStatus(format string, a ...any) {
	e.st.Status = fmt.Sprintf(format, a...)
	settings.SaveState(e.st)
}

func (e *Engine) root() string { return paths.ReleaseDir(e.st.Version) }

// ensureRelease: есть ли рабочая копия zapret; если нет — импорт из соседней папки или скачивание.
func (e *Engine) ensureRelease() bool {
	if e.st.Version != "" && release.IsValidRelease(e.root()) {
		return true
	}
	// Возможно, установщик уже положил релиз в releases\.
	if entries, err := os.ReadDir(paths.ReleasesDir()); err == nil {
		for _, en := range entries {
			if en.IsDir() && release.IsValidRelease(paths.ReleaseDir(en.Name())) &&
				(e.st.Version == "" || release.CompareVersions(en.Name(), e.st.Version) > 0 || !release.IsValidRelease(e.root())) {
				e.st.Version = en.Name()
			}
		}
		if e.st.Version != "" && release.IsValidRelease(e.root()) {
			settings.SaveState(e.st)
			return true
		}
	}
	e.setStatus("Скачиваю zapret…")
	ver, err := release.LatestVersion(e.cfg.Repo)
	if err != nil {
		logging.Printf("поиск релиза zapret: %v", err)
		e.st.CheckResult = "не удалось найти релиз"
		e.setStatus("Не найден релиз zapret")
		return false
	}
	if err := release.DownloadRelease(e.cfg.Repo, ver); err != nil {
		logging.Printf("скачивание zapret: %v", err)
		e.st.CheckResult = engineDownloadResult(ver, err)
		e.setStatus("%s", e.st.CheckResult)
		return false
	}
	logging.Printf("скачан zapret %s", ver)
	e.st.Version = ver
	e.st.LastCheck, e.st.CheckOK = time.Now().Round(0), true
	e.st.CheckResult = "всё актуально"
	settings.SaveState(e.st)
	return true
}

// checkUpdate — тихое обновление: скачать новую версию рядом, переключиться, старую оставить для отката.
func (e *Engine) updateDue() bool {
	return settings.UpdateDue(e.st, time.Duration(e.cfg.UpdateIntervalHours)*time.Hour, time.Now())
}

func (e *Engine) checkUpdate() {
	select {
	case <-e.stop:
		return
	default:
	}
	e.st.LastCheck, e.st.CheckOK = time.Now().Round(0), false
	e.st.CheckResult = "проверяю…"
	settings.SaveState(e.st)
	defer func() { settings.SaveState(e.st) }()

	// Сначала — обновление самого ZapretAuto.exe (служба перезапустится сама).
	started, result := selfUpdate()
	e.st.AppCheckResult = result
	if started {
		e.st.CheckResult = "проверка после перезапуска"
		return
	}

	latest, err := release.LatestVersion(e.cfg.Repo)
	if err != nil {
		logging.Printf("проверка обновлений: %v", err)
		e.st.CheckResult = "не удалось, повторю через 15 мин"
		return
	}
	if e.st.RejectedVersion != "" && release.CompareVersions(latest, e.st.RejectedVersion) == 0 {
		e.st.CheckOK, e.st.CheckResult = true, "пропущена сбойная версия zapret "+latest
		return
	}
	if release.CompareVersions(latest, e.st.Version) <= 0 {
		logging.Printf("проверка обновлений: установлена последняя версия %s", e.st.Version)
		e.st.CheckOK, e.st.CheckResult = true, "всё актуально"
		return
	}
	logging.Printf("найдена новая версия %s (текущая %s), скачиваю", latest, e.st.Version)
	if e.cmd == nil {
		e.setStatus("Обновляю zapret до %s…", latest)
	}
	if err := release.DownloadRelease(e.cfg.Repo, latest); err != nil {
		logging.Printf("обновление не удалось: %v", err)
		e.st.CheckResult = engineDownloadResult(latest, err)
		return
	}
	release.MigrateUserFiles(e.root(), paths.ReleaseDir(latest))

	e.stopWinws()
	e.st.PrevVersion, e.st.Version = e.st.Version, latest
	settings.SaveState(e.st)
	release.CleanupReleases(e.st.Version, e.st.PrevVersion)

	// Набор и параметры стратегий в новой версии могли поменяться — проверяем заново.
	if e.cfg.AutoSelect && e.cfg.Strategy == "" {
		e.autoselect()
	} else {
		e.startCurrent()
	}
	logging.Printf("обновлено до %s", latest)
	e.st.CheckOK, e.st.CheckResult = true, "zapret обновлён до "+latest
}

func engineDownloadResult(version string, err error) string {
	if errors.Is(err, release.ErrInvalidArchive) {
		return "Архив zapret " + version + " не прошёл проверку"
	}
	return "Не удалось подготовить zapret " + version
}

func (e *Engine) currentStrategy() string {
	if e.cfg.Strategy != "" {
		return e.cfg.Strategy
	}
	return e.st.Strategy
}

// startBest запускает сохранённую стратегию или подбирает её при необходимости.
func (e *Engine) startBest() {
	auto := e.cfg.AutoSelect && e.cfg.Strategy == ""
	if auto && e.currentStrategy() == "" {
		e.autoselect()
		return
	}
	e.startCurrent()
	if auto && e.st.Status == TargetsUnavailable && internetUp(e.cfg.ControlTarget) {
		e.autoselect()
	}
}

const TargetsUnavailable = "Не удалось подтвердить доступ к Discord и YouTube"

func (e *Engine) startCurrent() {
	defer func() { settings.SaveState(e.st) }()
	name := e.currentStrategy()
	if name == "" {
		name = "general"
	}
	if err := e.startWinws(name); err != nil {
		logging.Printf("запуск стратегии %q: %v", name, err)
		if name != "general" {
			if err := e.startWinws("general"); err != nil {
				logging.Printf("запуск general: %v", err)
			}
		}
	}
	if e.cmd == nil {
		e.st.Status = "Не получается запустить обход"
		return
	}
	e.setStatus("Проверяю Discord и YouTube…")
	ok := score(e.cfg.CheckTargets)
	logging.Printf("проверка после запуска: %d из %d", ok, len(e.cfg.CheckTargets))
	switch {
	case !e.alive():
		e.st.Status = "Не получается запустить обход"
	case ok*2 < len(e.cfg.CheckTargets):
		e.st.Status = TargetsUnavailable
	default:
		e.st.Status = ""
	}
}

// autoselect по очереди пробует все стратегии и оставляет ту, при которой открывается больше всего сайтов.
func (e *Engine) autoselect() {
	select {
	case <-e.stop:
		return
	default:
	}
	e.stopWinws()
	if !internetUp(e.cfg.ControlTarget) {
		logging.Printf("автоподбор отложен: нет интернета")
		e.startCurrent()
		return
	}
	names, err := release.ListStrategies(e.root())
	if err != nil || len(names) == 0 {
		logging.Printf("автоподбор: нет стратегий: %v", err)
		e.setStatus("Не найдены стратегии")
		return
	}
	// Начинаем с текущей: если она работает идеально, остальные не перебираем.
	if cur := e.currentStrategy(); cur != "" {
		for i, n := range names {
			if n == cur {
				names = append([]string{cur}, append(names[:i:i], names[i+1:]...)...)
				break
			}
		}
	}

	logging.Printf("автоподбор стратегии среди %d вариантов", len(names))
	best, bestScore := "", -1
	for i, n := range names {
		select {
		case <-e.stop:
			return
		default:
		}
		e.setStatus("Подбираю настройки: %d из %d…", i+1, len(names))
		if err := e.startWinws(n); err != nil {
			logging.Printf("  %s: не запускается: %v", n, err)
			continue
		}
		select {
		case <-e.stop:
			return
		case <-time.After(3 * time.Second):
		}
		s := score(e.cfg.CheckTargets)
		if !e.alive() {
			s = -1 // упал во время проверки
		}
		logging.Printf("  %s: %d/%d", n, s, len(e.cfg.CheckTargets))
		e.stopWinws()
		if s > bestScore {
			best, bestScore = n, s
		}
		if s == len(e.cfg.CheckTargets) {
			break
		}
	}
	select {
	case <-e.stop:
		return
	default:
	}
	if best == "" {
		best = "general"
	}
	logging.Printf("выбрана стратегия %q", best)
	e.st.Strategy = best
	e.st.LastSelect = time.Now()
	settings.SaveState(e.st)
	e.startCurrent()
}

func (e *Engine) startWinws(name string) error {
	select {
	case <-e.stop:
		return errors.New("служба останавливается")
	default:
	}
	e.stopWinws()
	root := e.root()
	release.EnsureUserLists(root)
	gf := release.GameFilterFor(e.cfg.GameFilter, e.cfg.GameFilterTCP, e.cfg.GameFilterUDP)
	args, err := release.ParseStrategy(root, name, gf)
	if err != nil {
		return err
	}
	if paths.PortableDir == "" {
		killStrayWinws()
	}

	engine, err := release.WinwsPath(root)
	if err != nil {
		return err
	}
	cmd := exec.Command(engine, args...)
	cmd.Dir = filepath.Dir(engine)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow}
	if err := cmd.Start(); err != nil {
		return err
	}
	e.attachJob(cmd.Process.Pid)

	exited := make(chan error, 1)
	go func() { exited <- cmd.Wait() }()

	// Если winws сразу падает (ошибка в аргументах, конфликт WinDivert) — это видно за пару секунд.
	select {
	case <-e.stop:
		e.cmd, e.exited = cmd, exited
		e.stopWinws()
		return errors.New("служба останавливается")
	case err := <-exited:
		if err == nil {
			err = errors.New("winws.exe сразу завершился")
		}
		return err
	case <-time.After(2 * time.Second):
	}
	e.cmd, e.exited, e.started = cmd, exited, time.Now()
	e.st.Status = "" // сохранится вызывающим кодом или при следующем saveState
	logging.Printf("запущен winws.exe: zapret %s, стратегия %q", e.st.Version, name)
	return nil
}

func (e *Engine) stopWinws() {
	if e.cmd == nil {
		return
	}
	_ = e.cmd.Process.Kill()
	select {
	case <-e.exited:
	case <-time.After(5 * time.Second):
	}
	e.cmd, e.exited = nil, nil
}

// attachJob кладёт winws.exe в Job Object: если служба аварийно умрёт, Windows сама убьёт winws.
func (e *Engine) attachJob(pid int) {
	if e.job == 0 {
		job, err := windows.CreateJobObject(nil, nil)
		if err != nil {
			return
		}
		info := windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION{}
		info.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
		if _, err := windows.SetInformationJobObject(job, windows.JobObjectExtendedLimitInformation,
			uintptr(unsafe.Pointer(&info)), uint32(unsafe.Sizeof(info))); err != nil {
			windows.CloseHandle(job)
			return
		}
		e.job = job
	}
	h, err := windows.OpenProcess(windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE, false, uint32(pid))
	if err != nil {
		return
	}
	_ = windows.AssignProcessToJobObject(e.job, h)
	windows.CloseHandle(h)
}

func runHidden(name string, args ...string) error {
	cmd := exec.Command(name, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow}
	return cmd.Run()
}

// unloadWinDivert выгружает драйвер WinDivert после остановки обхода,
// чтобы после выключения от программы ничего не оставалось в системе.
func unloadWinDivert() {
	m, err := mgr.Connect()
	if err != nil {
		return
	}
	defer m.Disconnect()
	for _, name := range []string{"WinDivert", "WinDivert14"} {
		if s, err := m.OpenService(name); err == nil {
			stopService(s)
			s.Close()
		}
	}
}

func killStrayWinws() {
	for _, name := range []string{"winws2.exe", "winws.exe"} {
		_ = runHidden("taskkill", "/IM", name, "/F")
	}
}

// enableTCPTimestamps — то же, что :tcp_enable в service.bat (нужно для --dpi-desync-fooling=ts).
func enableTCPTimestamps() {
	_ = runHidden("netsh", "interface", "tcp", "set", "global", "timestamps=enabled")
}
