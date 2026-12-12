package main

import (
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
)

func freePort(t *testing.T) int {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	p := l.Addr().(*net.TCPAddr).Port
	l.Close()
	return p
}

func TestCheckPortFree(t *testing.T) {
	if st := checkPort(freePort(t), httpProbe); st != PortFree {
		t.Fatalf("got %v", st)
	}
}

func serverPort(t *testing.T, s *httptest.Server) int {
	_, ps, _ := net.SplitHostPort(strings.TrimPrefix(s.URL, "http://"))
	p, _ := strconv.Atoi(ps)
	return p
}

func TestCheckPortHeldByLomod(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/status" {
			fmt.Fprint(w, "1")
			return
		}
		http.NotFound(w, r)
	}))
	defer s.Close()
	if st := checkPort(serverPort(t, s), httpProbe); st != PortLomod {
		t.Fatalf("got %v, want PortLomod", st)
	}
}

func TestCheckPortHeldByOtherProgram(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, "<html>some other web server</html>")
	}))
	defer s.Close()
	if st := checkPort(serverPort(t, s), httpProbe); st != PortOther {
		t.Fatalf("got %v, want PortOther", st)
	}
	// A raw TCP listener that speaks no HTTP.
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			c.Close()
		}
	}()
	if st := checkPort(l.Addr().(*net.TCPAddr).Port, func(string) (string, error) { return "", errors.New("no http") }); st != PortOther {
		t.Fatalf("raw listener: got %v", st)
	}
}

func TestIsLomodStatus(t *testing.T) {
	for in, want := range map[string]bool{"0": true, "1\n": true, " 2 ": true, "": false, "ok": false, "<html>": false, "12345": false} {
		if got := isLomodStatus(in); got != want {
			t.Errorf("isLomodStatus(%q) = %v", in, got)
		}
	}
}

func TestPortConflictMessages(t *testing.T) {
	if m := portConflictMessage(PortLomod, 8000); !strings.Contains(m, "8000") || !strings.Contains(m, "already running") {
		t.Errorf("lomod message: %q", m)
	}
	if m := portConflictMessage(PortOther, 8000); !strings.Contains(m, "another program") {
		t.Errorf("other message: %q", m)
	}
	if portConflictMessage(PortFree, 8000) != "" {
		t.Error("no message for a free port")
	}
}
