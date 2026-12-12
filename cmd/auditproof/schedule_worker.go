package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/azharyoosuf/auditproof/internal/httpapi"
	"github.com/azharyoosuf/auditproof/internal/ledger"
)

func scheduleEndpoint(origin, id string) (string, error) {
	u, e := url.Parse(origin)
	if e != nil || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || u.Opaque != "" || (u.Path != "" && u.Path != "/") || strings.ContainsAny(id, "/?#%") || len(id) != 36 {
		return "", errors.New("invalid schedule worker endpoint")
	}
	if u.Scheme != "https" && (u.Scheme != "http" || (u.Hostname() != "127.0.0.1" && u.Hostname() != "localhost" && u.Hostname() != "::1")) {
		return "", errors.New("schedule worker requires HTTPS or loopback HTTP")
	}
	for n, c := range id {
		if n == 8 || n == 13 || n == 18 || n == 23 {
			if c != '-' {
				return "", errors.New("invalid schedule ID")
			}
		} else if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
			return "", errors.New("invalid schedule ID")
		}
	}
	u.Path = "/api/finance/schedules/" + id + "/capture"
	return u.String(), nil
}
func workerPost(ctx context.Context, client *http.Client, endpoint, token string, limit int, result any) error {
	requestCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	req, e := http.NewRequestWithContext(requestCtx, http.MethodPost, endpoint, strings.NewReader(fmt.Sprintf(`{"limit":%d}`, limit)))
	if e != nil {
		return errors.New("invalid worker request")
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	response, e := client.Do(req)
	if e != nil {
		return errors.New("worker request failed")
	}
	defer response.Body.Close()
	b, e := io.ReadAll(io.LimitReader(response.Body, (1<<20)+1))
	if e != nil || len(b) > 1<<20 {
		return errors.New("worker response exceeds bounds")
	}
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("worker request refused (HTTP %d)", response.StatusCode)
	}
	decoder := json.NewDecoder(bytes.NewReader(b))
	decoder.DisallowUnknownFields()
	if decoder.Decode(result) != nil {
		return errors.New("invalid worker response")
	}
	var trailing any
	if decoder.Decode(&trailing) != io.EOF {
		return errors.New("invalid worker response")
	}
	return nil
}
func scheduleTick(ctx context.Context, client *http.Client, endpoint, token string, limit int) (int, error) {
	var captures []ledger.ReportCapture
	if e := workerPost(ctx, client, endpoint, token, limit, &captures); e != nil {
		return 0, e
	}
	if len(captures) > limit {
		return 0, errors.New("invalid capture response")
	}
	return len(captures), nil
}
func reportIssueTick(ctx context.Context, client *http.Client, endpoint, token string, limit int) (int, error) {
	var results []struct {
		ID             string `json:"id"`
		ManifestSHA256 string `json:"manifest_sha256"`
		Replay         bool   `json:"replay"`
	}
	if e := workerPost(ctx, client, endpoint, token, limit, &results); e != nil {
		return 0, e
	}
	if len(results) > limit {
		return 0, errors.New("invalid report response")
	}
	return len(results), nil
}
func runScheduleWorker(ctx context.Context, args []string, out io.Writer) error {
	flags := flag.NewFlagSet("schedule-worker", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	origin := flags.String("origin", "", "exact API origin")
	id := flags.String("schedule", "", "immutable schedule ID")
	tokenFile := flags.String("token-file", "", "private machine token file")
	interval := flags.Duration("interval", time.Minute, "poll interval (5s–1h)")
	limit := flags.Int("limit", 10, "maximum periods per tick (1–10)")
	once := flags.Bool("once", false, "perform one bounded tick")
	issueReports := flags.Bool("issue-reports", false, "also issue oldest unreported captures (finance:report scope required)")
	if flags.Parse(args) != nil || flags.NArg() != 0 || *tokenFile == "" || *interval < 5*time.Second || *interval > time.Hour || *limit < 1 || *limit > 10 {
		return errors.New("invalid schedule-worker arguments")
	}
	endpoint, e := scheduleEndpoint(*origin, *id)
	if e != nil {
		return e
	}
	client := &http.Client{Timeout: 30 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return errors.New("worker redirects forbidden") }}
	defer client.CloseIdleConnections()
	for {
		if e = ctx.Err(); e != nil {
			return e
		}
		token, err := httpapi.ReadMachineToken(*tokenFile)
		if err != nil {
			return err
		}
		n, err := scheduleTick(ctx, client, endpoint, token, *limit)
		if err != nil {
			return err
		}
		if _, err = fmt.Fprintf(out, "captured_periods=%d\n", n); err != nil {
			return err
		}
		if *issueReports {
			reportURL, _ := url.Parse(endpoint)
			reportURL.Path = "/api/finance/reports/issue-due"
			n, err = reportIssueTick(ctx, client, reportURL.String(), token, *limit)
			if err != nil {
				return err
			}
			if _, err = fmt.Fprintf(out, "issued_reports=%d\n", n); err != nil {
				return err
			}
		}
		if *once {
			return nil
		}
		timer := time.NewTimer(*interval)
		select {
		case <-ctx.Done():
			timer.Stop()
			return ctx.Err()
		case <-timer.C:
		}
	}
}
