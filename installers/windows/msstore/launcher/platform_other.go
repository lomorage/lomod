//go:build !windows

package main

import (
	"fmt"
	"os"
	"os/exec"
	"syscall"
)

const trayAvailable = false

func runTray(a *App) { runHeadless(a) }

func hiddenProcAttr() *syscall.SysProcAttr { return nil }

func openURL(u string) error { return exec.Command("xdg-open", u).Start() }

func alertBlocking(title, msg string) { fmt.Fprintf(os.Stderr, "%s: %s\n", title, msg) }

func acquireSingleton() (release func(), first bool) { return func() {}, true }
