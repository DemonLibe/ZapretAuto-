package vpn

import (
	"bytes"
	"errors"
	"fmt"
	"golang.org/x/sys/windows"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"syscall"
	"time"
	"unsafe"
	"zapretauto/internal/features/service"
	"zapretauto/internal/shared/windowsui"
)

type Session struct {
	stop windows.Handle
	done chan error
}

func eventName(pid int) *uint16 {
	return windows.StringToUTF16Ptr(fmt.Sprintf("Local\\ZapretAutoStop%d", pid))
}
func Connected() bool {
	i, err := net.InterfaceByName("ZapretAutoVPN")
	return err == nil && i.Flags&net.FlagUp != 0
}
func Start(id string) (*Session, error) {
	if _, err := load(id); err != nil {
		return nil, err
	}
	if Connected() {
		return nil, errors.New("туннель уже используется")
	}
	pid := os.Getpid()
	h, err := windows.CreateEvent(nil, 1, 0, eventName(pid))
	if err != nil {
		if h != 0 {
			windows.CloseHandle(h)
		}
		return nil, err
	}
	s := &Session{h, make(chan error, 1)}
	go func() {
		if windowsui.IsAdmin() {
			s.done <- Run(id, pid)
		} else {
			s.done <- service.RunElevatedWait(fmt.Sprintf("vpn-helper %s %d", id, pid))
		}
		close(s.done)
	}()
	for range 200 {
		select {
		case <-s.done:
			windows.CloseHandle(h)
			return nil, errors.New("не удалось запустить VPN. Проверьте профиль и разрешение администратора")
		case <-time.After(150 * time.Millisecond):
			if Connected() {
				return s, nil
			}
		}
	}
	s.Stop()
	return nil, errors.New("туннель VPN не появился")
}
func (s *Session) Ended() bool {
	select {
	case <-s.done:
		return true
	default:
		return false
	}
}
func (s *Session) Stop() { windows.SetEvent(s.stop); <-s.done; windows.CloseHandle(s.stop) }

func Helper(id, pid string) error {
	n, err := strconv.Atoi(pid)
	if err != nil || n <= 0 || !windowsui.IsAdmin() {
		return invalid
	}
	return Run(id, n)
}
func Run(id string, pid int) error {
	event, err := windows.OpenEvent(windows.SYNCHRONIZE, false, eventName(pid))
	if err != nil {
		return err
	}
	defer windows.CloseHandle(event)
	parent, err := windows.OpenProcess(windows.SYNCHRONIZE, false, uint32(pid))
	if err != nil {
		return err
	}
	defer windows.CloseHandle(parent)
	out, err := load(id)
	if err != nil {
		return err
	}
	data, err := config(out)
	if err != nil {
		return err
	}
	root, err := windows.KnownFolderPath(windows.FOLDERID_ProgramFiles, 0)
	if err != nil {
		return err
	}
	dir := filepath.Join(root, "sing-box")
	if binary != nil {
		dir, err = os.MkdirTemp(root, "ZapretAutoVPN-")
		if err != nil {
			return err
		}
		defer os.RemoveAll(dir)
		if err = os.WriteFile(filepath.Join(dir, "sing-box.exe"), binary, 0700); err != nil {
			return err
		}
	}
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return err
	}
	defer windows.CloseHandle(job)
	var info windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION
	info.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
	if _, err = windows.SetInformationJobObject(job, windows.JobObjectExtendedLimitInformation, uintptr(unsafe.Pointer(&info)), uint32(unsafe.Sizeof(info))); err != nil {
		return err
	}
	cmd := exec.Command(filepath.Join(dir, "sing-box.exe"), "run", "-c", "stdin")
	cmd.Dir = dir
	cmd.Stdin = bytes.NewReader(data)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	if err = cmd.Start(); err != nil {
		return err
	}
	defer cmd.Wait()
	defer cmd.Process.Kill()
	h, err := windows.OpenProcess(windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE|windows.SYNCHRONIZE, false, uint32(cmd.Process.Pid))
	if err != nil {
		return err
	}
	defer windows.CloseHandle(h)
	if err = windows.AssignProcessToJobObject(job, h); err != nil {
		return err
	}
	_, err = windows.WaitForMultipleObjects([]windows.Handle{event, parent, h}, false, windows.INFINITE)
	return err
}
