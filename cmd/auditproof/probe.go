package main

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"flag"
	"io"
	"net/http"
	"net/url"
	"time"

	"github.com/azharyoosuf/auditproof/internal/httpapi"
)

// runProbe deliberately emits no response body, tenant, token or connection error.
func runProbe(ctx context.Context, args []string, out io.Writer) error {
	f := flag.NewFlagSet("probe", flag.ContinueOnError)
	f.SetOutput(io.Discard)
	origin := f.String("origin", "", "exact HTTPS origin")
	mode := f.String("mode", "readiness", "readiness or liveness")
	tokenFile := f.String("token-file", "", "private read-scoped token")
	caFile := f.String("ca-file", "", "optional PEM CA bundle")
	if f.Parse(args) != nil || f.NArg() != 0 || (*mode != "readiness" && *mode != "liveness") {
		return errors.New("invalid probe arguments")
	}
	u, err := url.Parse(*origin)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.Path != "" || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || u.Opaque != "" {
		return errors.New("probe requires an exact HTTPS origin")
	}
	tlsConfig := &tls.Config{MinVersion: tls.VersionTLS12}
	if *caFile != "" {
		b, e := readDeploymentFile(*caFile, 65536, true)
		if e != nil {
			return errors.New("invalid probe CA")
		}
		tlsConfig.RootCAs = x509.NewCertPool()
		if !tlsConfig.RootCAs.AppendCertsFromPEM(b) {
			return errors.New("invalid probe CA")
		}
	}
	path := "/healthz"
	token := ""
	timeout := 10 * time.Second
	headerTimeout := 5 * time.Second
	if *mode == "readiness" {
		path = "/api/readiness"
		timeout = 25 * time.Second
		headerTimeout = 20 * time.Second
		token, err = httpapi.ReadMachineToken(*tokenFile)
		if err != nil {
			return errors.New("probe token unavailable")
		}
	} else if *tokenFile != "" {
		return errors.New("liveness probe does not accept credentials")
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, *origin+path, nil)
	if err != nil {
		return errors.New("invalid probe origin")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	transport := &http.Transport{TLSClientConfig: tlsConfig, TLSHandshakeTimeout: 5 * time.Second, ResponseHeaderTimeout: headerTimeout}
	defer transport.CloseIdleConnections()
	client := &http.Client{Transport: transport, Timeout: timeout, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := client.Do(req)
	if err != nil {
		return errors.New("probe transport failed")
	}
	defer res.Body.Close()
	b, err := io.ReadAll(io.LimitReader(res.Body, 4097))
	var body struct {
		Status           string `json:"status"`
		Ready            bool   `json:"ready"`
		TrustMode        string `json:"trust_mode"`
		CheckpointStatus string `json:"checkpoint_status"`
		Unanchored       *int64 `json:"unanchored_count"`
	}
	valid := err == nil && len(b) <= 4096 && res.StatusCode == http.StatusOK && json.Unmarshal(b, &body) == nil
	if *mode == "readiness" {
		valid = valid && body.Ready && body.TrustMode == "retained_manifest" && body.CheckpointStatus == "retained" && body.Unanchored != nil && *body.Unanchored == 0
	} else {
		valid = valid && body.Status == "ok"
	}
	if !valid {
		return errors.New("probe not healthy")
	}
	return json.NewEncoder(out).Encode(map[string]string{"probe": *mode, "status": "ok"})
}
