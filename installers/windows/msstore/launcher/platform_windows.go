//go:build windows

package main

import (
	"syscall"

	"golang.org/x/sys/windows"
)

const createNoWindow = 0x08000000

func hiddenProcAttr() *syscall.SysProcAttr {
	return &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow}
}

func shellOpen(target string) error {
	verb, _ := windows.UTF16PtrFromString("open")
	file, err := windows.UTF16PtrFromString(target)
	if err != nil {
		return err
	}
	return windows.ShellExecute(0, verb, file, nil, nil, windows.SW_SHOWNORMAL)
}

func openURL(u string) error { return shellOpen(u) }

func alertBlocking(title, msg string) {
	t, _ := windows.UTF16PtrFromString(title)
	m, _ := windows.UTF16PtrFromString(msg)
	_, _ = windows.MessageBox(0, m, t, windows.MB_OK|windows.MB_ICONWARNING|windows.MB_SETFOREGROUND)
}

// acquireSingleton keeps one launcher per user session (the PowerShell tray's
// Local\Lomorage.TrayIcon mutex, under a Store-specific name).
func acquireSingleton() (release func(), first bool) {
	name, _ := windows.UTF16PtrFromString(`Local\Lomorage.Store.Launcher`)
	h, err := windows.CreateMutex(nil, false, name)
	if err == windows.ERROR_ALREADY_EXISTS {
		if h != 0 {
			windows.CloseHandle(h)
		}
		return func() {}, false
	}
	if err != nil {
		return func() {}, true // no mutex: better to run than refuse
	}
	return func() { windows.CloseHandle(h) }, true
}
