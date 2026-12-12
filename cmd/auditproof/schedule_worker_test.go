package main

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/azharyoosuf/auditproof/internal/httpapi"
)

func TestScheduleWorkerEndpoint(t *testing.T) {
	id := "019b02fa-7000-7000-8000-000000000001"
	for _, origin := range []string{"https://customer.example", "http://127.0.0.1:1234", "http://[::1]:1234"} {
		if _, e := scheduleEndpoint(origin, id); e != nil {
			t.Fatal(e)
		}
	}
	for _, origin := range []string{"http://customer.example", "https://user:password@example.com", "https://example.com/path", "https://example.com?override=1", "ftp://example.com", "https://example.com#fragment"} {
		if _, e := scheduleEndpoint(origin, id); e == nil {
			t.Fatalf("accepted unsafe origin %q", origin)
		}
	}
	if _, e := scheduleEndpoint("https://example.com", strings.Repeat("x", 36)); e == nil {
		t.Fatal("invalid ID accepted")
	}
}
func TestScheduleWorkerTick(t *testing.T) {
	token := strings.Repeat("s", 48)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+token || r.Method != "POST" {
			t.Error("worker authorization/method")
		}
		switch r.URL.Path {
		case "/ok":
			w.Write([]byte("[]"))
		case "/redirect":
			http.Redirect(w, r, "/ok", 302)
		case "/secret":
			w.WriteHeader(403)
			w.Write([]byte(token))
		case "/oversize":
			w.Write([]byte(strings.Repeat("x", (1<<20)+1)))
		case "/extra":
			w.Write([]byte("[] {}"))
		}
	}))
	defer server.Close()
	client := &http.Client{Timeout: time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	if n, e := scheduleTick(context.Background(), client, server.URL+"/ok", token, 10); e != nil || n != 0 {
		t.Fatal(n, e)
	}
	for _, path := range []string{"/redirect", "/secret", "/oversize", "/extra"} {
		if _, e := scheduleTick(context.Background(), client, server.URL+path, token, 10); e == nil || strings.Contains(e.Error(), token) {
			t.Fatalf("unsafe response handling %s: %v", path, e)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, e := scheduleTick(ctx, client, server.URL+"/ok", token, 10); e == nil {
		t.Fatal("cancel ignored")
	}
}
func TestScheduleWorkerPrivateTokenAndOnce(t *testing.T) {
	root := identityTestDir(t)
	path := filepath.Join(root, "worker-token")
	token := strings.Repeat("s", 48)
	if e := os.WriteFile(path, []byte(token+"\n"), 0600); e != nil {
		t.Fatal(e)
	}
	if got, e := httpapi.ReadMachineToken(path); e != nil || got != token {
		t.Fatal("private token read", e)
	}
	link := filepath.Join(root, "link")
	if e := os.Symlink(path, link); e != nil {
		t.Fatal(e)
	}
	if _, e := httpapi.ReadMachineToken(link); e == nil {
		t.Fatal("symlink accepted")
	}
	if e := os.Chmod(path, 0644); e != nil {
		t.Fatal(e)
	}
	if _, e := httpapi.ReadMachineToken(path); e == nil {
		t.Fatal("public token accepted")
	}
	os.Chmod(path, 0600)
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { calls++; w.Write([]byte("[]")) }))
	defer server.Close()
	var out bytes.Buffer
	args := []string{"--origin", server.URL, "--schedule", "019b02fa-7000-7000-8000-000000000001", "--token-file", path, "--once"}
	if e := runScheduleWorker(context.Background(), args, &out); e != nil || calls != 1 || out.String() != "captured_periods=0\n" {
		t.Fatal(e, calls, out.String())
	}
	if e := os.WriteFile(path, []byte("bad token"), 0600); e != nil {
		t.Fatal(e)
	}
	if e := runScheduleWorker(context.Background(), args, &out); e == nil || calls != 1 {
		t.Fatal("invalid token used")
	}
}

func TestScheduleWorkerReportOptInAndRedirect(t *testing.T) {
	root := identityTestDir(t)
	path := filepath.Join(root, "worker-token")
	token := strings.Repeat("s", 48)
	if e := os.WriteFile(path, []byte(token), 0600); e != nil {
		t.Fatal(e)
	}
	paths := []string{}
	redirect := false
	forwarded := false
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+token {
			t.Error("missing named machine token")
		}
		if r.URL.Path == "/forwarded" {
			forwarded = true
		}
		paths = append(paths, r.URL.Path)
		if redirect {
			http.Redirect(w, r, "/forwarded", 302)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte("[]"))
	}))
	defer server.Close()
	args := []string{"--origin", server.URL, "--schedule", "019b02fa-7000-7000-8000-000000000001", "--token-file", path, "--once", "--issue-reports"}
	var out bytes.Buffer
	if e := runScheduleWorker(context.Background(), args, &out); e != nil || len(paths) != 2 || paths[1] != "/api/finance/reports/issue-due" || out.String() != "captured_periods=0\nissued_reports=0\n" {
		t.Fatal(e, paths, out.String())
	}
	redirect = true
	if e := runScheduleWorker(context.Background(), args, &out); e == nil || forwarded || strings.Contains(e.Error(), token) {
		t.Fatal("production worker redirect was followed or leaked token", e)
	}
}
