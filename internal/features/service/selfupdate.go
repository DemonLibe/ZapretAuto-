//go:build windows

package service

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/windows/svc"
	"golang.org/x/sys/windows/svc/mgr"

	"zapretauto/internal/entities/release"
	"zapretauto/internal/shared/buildinfo"
	"zapretauto/internal/shared/logging"
	"zapretauto/internal/shared/paths"
)

// Репозиторий, из релизов которого обновляется сам ZapretAuto.exe.
const appRepo = "DemonLibe/ZapretAuto-"

// latestAppVersion — тег последнего релиза самого ZapretAuto.
func latestAppVersion() (string, error) {
	tag, err := release.LatestReleaseTag(appRepo)
	if err != nil {
		return "", err
	}
	return "v" + tag, nil
}

// selfUpdate скачивает новый ZapretAuto.exe, подменяет установленный и
// перезапускает службу через отдельный процесс. Возвращает true, если обновление началось.
func selfUpdate() (started bool, result string) {
	if buildinfo.Version == "dev" || paths.PortableDir != "" {
		return false, "самообновление недоступно для этой сборки"
	}
	tag, err := latestAppVersion()
	if err != nil {
		logging.Printf("самообновление: %v", err)
		return false, "не удалось проверить релиз"
	}
	if release.CompareVersions(strings.TrimPrefix(tag, "v"), strings.TrimPrefix(buildinfo.Version, "v")) <= 0 {
		return false, "всё актуально"
	}
	if bad, _ := os.ReadFile(skipVersionPath()); strings.TrimSpace(string(bad)) == tag {
		return false, "пропущен сбойный релиз " + tag
	}
	logging.Printf("самообновление: вышел ZapretAuto %s (у нас %s)", tag, buildinfo.Version)

	exe := paths.InstalledExe()
	newExe, oldExe := exe+".new", exe+".old"
	url := fmt.Sprintf("https://github.com/%s/releases/download/%s/ZapretAuto.exe", appRepo, tag)
	if err := release.DownloadFile(url, newExe); err != nil {
		logging.Printf("самообновление: скачивание: %v", err)
		os.Remove(newExe)
		return false, "не удалось скачать " + tag
	}
	if head, err := os.ReadFile(newExe); err != nil || len(head) < 1<<20 || !bytes.HasPrefix(head, []byte("MZ")) {
		logging.Printf("самообновление: скачанный файл не похож на exe")
		os.Remove(newExe)
		return false, "файл релиза повреждён"
	}
	// Запущенный exe нельзя удалить, но можно переименовать.
	os.Remove(oldExe)
	if err := os.Rename(exe, oldExe); err != nil {
		logging.Printf("самообновление: %v", err)
		return false, "не удалось заменить EXE"
	}
	if err := os.Rename(newExe, exe); err != nil {
		if restoreErr := os.Rename(oldExe, exe); restoreErr != nil {
			logging.Printf("самообновление: не удалось вернуть прежний exe: %v", restoreErr)
		}
		logging.Printf("самообновление: %v", err)
		return false, "не удалось установить " + tag
	}
	cmd := exec.Command(exe, "restart-service")
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow}
	if err := cmd.Start(); err != nil {
		logging.Printf("самообновление: перезапуск: %v", err)
		if restoreErr := os.Rename(oldExe, exe); restoreErr != nil {
			logging.Printf("самообновление: не удалось вернуть прежний exe: %v", restoreErr)
		} else if skipErr := os.WriteFile(skipVersionPath(), []byte(tag), 0o644); skipErr != nil {
			logging.Printf("самообновление: не удалось сохранить пропущенную версию: %v", skipErr)
		}
		return false, "не удалось перезапустить службу"
	}
	logging.Printf("самообновление: перезапускаюсь в версии %s", tag)
	return true, "перезапуск для " + tag
}

// restartService вызывается новым exe после самообновления: перезапускает службу,
// а если новая версия не стартует — возвращает старый exe.
func RestartService() error {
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

	stopService(s)
	if startAndWait(s) {
		registerUninstallEntry()
		logging.Printf("самообновление: служба работает в версии %s", buildinfo.Version)
		return nil
	}
	logging.Printf("самообновление: новая версия не запустилась, возвращаю старую")
	stopService(s)
	_ = os.WriteFile(skipVersionPath(), []byte(buildinfo.Version), 0o644)
	exe := paths.InstalledExe()
	if _, err := os.Stat(exe + ".old"); err == nil {
		os.Remove(exe + ".bad")
		_ = os.Rename(exe, exe+".bad")
		_ = os.Rename(exe+".old", exe)
	}
	if !startAndWait(s) {
		return errors.New("служба не запускается")
	}
	return nil
}

func skipVersionPath() string { return paths.InstalledExe() + ".skip" }

func startAndWait(s *mgr.Service) bool {
	if err := s.Start(); err != nil {
		return false
	}
	// Проверяем, что служба не упала сразу после старта.
	time.Sleep(15 * time.Second)
	st, err := s.Query()
	return err == nil && st.State == svc.Running
}
