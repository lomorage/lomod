package main

import (
	"fmt"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// PortState is what is on lomod's port before the launcher starts it.
type PortState int

const (
	PortFree PortState = iota
	// PortLomod: something answers /status like lomod does, most likely the
	// PowerShell-installed Lomorage (lomorage.com/windows/install.ps1).
	PortLomod
	// PortOther: another program holds the port.
	PortOther
)

// checkPort connects rather than listens, so the check itself never triggers a Windows
// Firewall prompt for lomorage.exe.
func checkPort(port int, probe func(url string) (string, error)) PortState {
	c, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", port), 700*time.Millisecond)
	if err != nil {
		return PortFree
	}
	c.Close()
	if probe != nil {
		if body, err := probe(fmt.Sprintf("http://127.0.0.1:%d/status", port)); err == nil && isLomodStatus(body) {
			return PortLomod
		}
	}
	return PortOther
}

// isLomodStatus: lomod's GET /status body is a bare small integer (common.SystemStatus).
func isLomodStatus(body string) bool {
	s := strings.TrimSpace(body)
	if s == "" || len(s) > 3 {
		return false
	}
	_, err := strconv.Atoi(s)
	return err == nil
}

func httpProbe(url string) (string, error) {
	c := http.Client{Timeout: 2 * time.Second}
	resp, err := c.Get(url)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("status %d", resp.StatusCode)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, 64))
	return string(b), err
}

func portConflictMessage(st PortState, port int) string {
	switch st {
	case PortLomod:
		return fmt.Sprintf("Another copy of Lomorage is already running on port %d, probably the version "+
			"installed from lomorage.com with PowerShell.\n\nThe Microsoft Store version did not start a second copy. "+
			"\"Open Lomorage\" opens the copy that is running. To use the Store version instead, quit the other "+
			"Lomorage from its tray icon (or uninstall it), then choose Start here.", port)
	case PortOther:
		return fmt.Sprintf("Lomorage could not start: port %d is already used by another program.\n\n"+
			"Close that program, then choose Start from the Lomorage tray icon.", port)
	}
	return ""
}

func portStatusLine(st PortState, port int) string {
	switch st {
	case PortLomod:
		return fmt.Sprintf("Another Lomorage is using port %d", port)
	case PortOther:
		return fmt.Sprintf("Port %d is in use - stopped", port)
	}
	return "Lomorage is stopped"
}
