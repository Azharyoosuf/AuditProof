package main

import (
	"bytes"
	"context"
	"encoding/pem"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestProbeSlowReadinessAndParentCancellation(t *testing.T) {
	dir := t.TempDir()
	if err := os.Chmod(dir, 0700); err != nil {
		t.Fatal(err)
	}
	token := strings.Repeat("synthetic-probe-token-", 3)
	tokenFile := filepath.Join(dir, "token")
	if err := os.WriteFile(tokenFile, []byte(token), 0600); err != nil {
		t.Fatal(err)
	}
	started := make(chan struct{}, 2)
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/readiness" || r.Header.Get("Authorization") != "Bearer "+token {
			t.Error("probe route or credential")
			return
		}
		started <- struct{}{}
		timer := time.NewTimer(6 * time.Second)
		defer timer.Stop()
		select {
		case <-timer.C:
			w.Write([]byte(`{"ready":true,"trust_mode":"retained_manifest","checkpoint_status":"retained","unanchored_count":0}`))
		case <-r.Context().Done():
		}
	}))
	defer server.Close()
	ca := filepath.Join(dir, "ca")
	if err := os.WriteFile(ca, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: server.Certificate().Raw}), 0600); err != nil {
		t.Fatal(err)
	}
	args := []string{"--origin", server.URL, "--token-file", tokenFile, "--ca-file", ca}
	var out bytes.Buffer
	if err := runProbe(context.Background(), args, &out); err != nil {
		t.Fatal("valid slow readiness failed", err)
	}
	if out.String() != "{\"probe\":\"readiness\",\"status\":\"ok\"}\n" {
		t.Fatal("unexpected readiness output")
	}
	<-started
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	out.Reset()
	done := make(chan error, 1)
	go func() { done <- runProbe(ctx, args, &out) }()
	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("cancel test did not reach server")
	}
	cancel()
	select {
	case err := <-done:
		if err == nil || err.Error() != "probe transport failed" || out.Len() != 0 {
			t.Fatal("canceled probe reported success or disclosed details", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("probe ignored parent cancellation")
	}
}

func TestProbeTLSAndTruthfulReadiness(t *testing.T) {
	dir := t.TempDir()
	if err := os.Chmod(dir, 0700); err != nil {
		t.Fatal(err)
	}
	token := strings.Repeat("synthetic-probe-token-", 3)
	tokenFile := filepath.Join(dir, "token")
	if err := os.WriteFile(tokenFile, []byte(token), 0600); err != nil {
		t.Fatal(err)
	}
	response := `{"ready":true,"trust_mode":"retained_manifest","checkpoint_status":"retained","unanchored_count":0}`
	code := 200
	var redirected atomic.Bool
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/redirect-target" {
			redirected.Store(true)
			w.Write([]byte(`{"ready":true,"trust_mode":"retained_manifest","checkpoint_status":"retained","unanchored_count":0}`))
			return
		}
		if r.URL.Path == "/healthz" {
			if r.Header.Get("Authorization") != "" {
				t.Error("liveness leaked token")
			}
			w.Write([]byte(`{"status":"ok"}`))
			return
		}
		if r.URL.Path != "/api/readiness" || r.Header.Get("Authorization") != "Bearer "+token {
			t.Error("probe route or credential")
		}
		if code == http.StatusFound {
			w.Header().Set("Location", "/redirect-target")
		}
		w.WriteHeader(code)
		w.Write([]byte(response))
	}))
	defer server.Close()
	ca := filepath.Join(dir, "ca")
	if err := os.WriteFile(ca, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: server.Certificate().Raw}), 0600); err != nil {
		t.Fatal(err)
	}
	args := []string{"--origin", server.URL, "--token-file", tokenFile, "--ca-file", ca}
	var out bytes.Buffer
	if err := runProbe(context.Background(), args, &out); err != nil || strings.Contains(out.String(), token) {
		t.Fatal("valid readiness failed or leaked credential", err)
	}
	for _, test := range []struct {
		name, body string
		code       int
	}{
		{"pending", `{"ready":true,"trust_mode":"retained_manifest","checkpoint_status":"retained","unanchored_count":1}`, 200},
		{"legacy", `{"ready":true,"trust_mode":"legacy_checkpoint","checkpoint_status":"retained","unanchored_count":0}`, 200},
		{"missing_count", `{"ready":true,"trust_mode":"retained_manifest","checkpoint_status":"retained"}`, 200},
		{"unavailable", `{"ready":true}`, 503},
		{"oversize", strings.Repeat("x", 4097), 200},
		{"redirect", `{"ready":true}`, 302},
	} {
		t.Run(test.name, func(t *testing.T) {
			response, code = test.body, test.code
			out.Reset()
			if err := runProbe(context.Background(), args, &out); err == nil || out.Len() != 0 {
				t.Fatal("unhealthy probe reported success")
			}
			if redirected.Load() {
				t.Fatal("probe followed redirect")
			}
		})
	}
	if err := runProbe(context.Background(), []string{"--origin", server.URL, "--token-file", tokenFile}, &out); err == nil {
		t.Fatal("untrusted TLS CA accepted")
	}
	if err := runProbe(context.Background(), []string{"--origin", server.URL, "--mode", "liveness", "--ca-file", ca}, &out); err != nil {
		t.Fatal(err)
	}
}

func TestProbeRejectsCredentialBearingOrigins(t *testing.T) {
	for _, origin := range []string{"http://localhost", "https://secret@localhost", "https://localhost/path", "https://localhost?", "https://localhost#fragment"} {
		var out bytes.Buffer
		err := runProbe(context.Background(), []string{"--origin", origin}, &out)
		if err == nil || strings.Contains(err.Error(), "secret") || out.Len() > 0 {
			t.Fatal("unsafe origin or disclosure")
		}
	}
}

func TestProbeRejectsReplaceableCATrust(t *testing.T) {
	for _, scenario := range []string{"public-file", "writable-directory", "symlink"} {
		t.Run(scenario, func(t *testing.T) {
			o, dir := deploymentFixture(t)
			ca := o.certificateFile
			switch scenario {
			case "public-file":
				if err := os.Chmod(ca, 0644); err != nil {
					t.Fatal(err)
				}
			case "writable-directory":
				if err := os.Chmod(dir, 0770); err != nil {
					t.Fatal(err)
				}
			case "symlink":
				link := filepath.Join(dir, "link")
				if err := os.Symlink(ca, link); err != nil {
					t.Fatal(err)
				}
				ca = link
			}
			var out bytes.Buffer
			err := runProbe(context.Background(), []string{"--origin", "https://localhost", "--ca-file", ca}, &out)
			if err == nil || err.Error() != "invalid probe CA" || out.Len() != 0 {
				t.Fatal("replaceable trust anchor not rejected before use")
			}
		})
	}
}
