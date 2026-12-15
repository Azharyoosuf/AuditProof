package main

import (
	"crypto/tls"
	"errors"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/azharyoosuf/auditproof/internal/httpapi"
	"github.com/jackc/pgx/v5/pgconn"
)

const deploymentSecretLimit = 16 << 10

type deploymentOptions struct {
	mode, origin, retainedConfig, databaseFile, certificateFile, keyFile string
}

// Deployment credentials are operator-owned files. Errors never include their contents.
func readDeploymentFile(path string, limit int64, private bool) ([]byte, error) {
	absolute, err := filepath.Abs(path)
	if err != nil || (private && httpapi.ValidatePrivatePath(absolute) != nil) {
		return nil, errors.New("unsafe deployment file path")
	}
	before, err := os.Lstat(absolute)
	if err != nil || !before.Mode().IsRegular() || before.Size() > limit || (private && (!deploymentFileOwned(before) || (before.Mode().Perm() != 0600 && before.Mode().Perm() != 0400))) {
		return nil, errors.New("deployment file unavailable or unsafe")
	}
	file, err := os.Open(absolute)
	if err != nil {
		return nil, errors.New("deployment file unavailable")
	}
	defer file.Close()
	after, err := file.Stat()
	if err != nil || !os.SameFile(before, after) || !after.Mode().IsRegular() || after.Mode().Perm() != before.Mode().Perm() || (private && !deploymentFileOwned(after)) {
		return nil, errors.New("deployment file changed")
	}
	data, err := io.ReadAll(io.LimitReader(file, limit+1))
	if err != nil || int64(len(data)) > limit || len(data) == 0 {
		return nil, errors.New("deployment file empty or oversized")
	}
	final, err := os.Lstat(absolute)
	if err != nil || !os.SameFile(after, final) || !final.Mode().IsRegular() || final.Mode().Perm() != after.Mode().Perm() || final.Size() != after.Size() || !final.ModTime().Equal(after.ModTime()) || (private && !deploymentFileOwned(final)) {
		return nil, errors.New("deployment file changed while reading")
	}
	return data, nil
}

func prepareDeployment(options deploymentOptions, environmentURL string) (string, *tls.Config, error) {
	fail := func(message string) (string, *tls.Config, error) { return "", nil, errors.New(message) }
	if options.mode != "reference" && options.mode != "hardened" {
		return fail("deployment mode must be reference or hardened")
	}
	origin, err := url.Parse(options.origin)
	if err != nil || origin.Host == "" || origin.Hostname() == "" || (origin.Scheme != "https" && origin.Scheme != "http") || origin.Path != "" || origin.RawQuery != "" || origin.ForceQuery || origin.Fragment != "" || origin.User != nil {
		return fail("origin must be an exact http(s) origin")
	}
	if origin.Scheme == "http" && origin.Hostname() != "localhost" && origin.Hostname() != "127.0.0.1" && origin.Hostname() != "::1" {
		return fail("non-loopback origins require HTTPS")
	}
	if (options.certificateFile == "") != (options.keyFile == "") {
		return fail("TLS certificate and key must be supplied together")
	}
	if options.databaseFile != "" && environmentURL != "" {
		return fail("database file and AUDITPROOF_DATABASE_URL are mutually exclusive")
	}
	if options.mode == "hardened" && (options.retainedConfig == "" || origin.Scheme != "https" || options.certificateFile == "" || options.databaseFile == "") {
		return fail("hardened deployment requires retained trust, HTTPS, direct TLS and a private database URL file")
	}
	var transport *tls.Config
	if options.certificateFile != "" {
		if origin.Scheme != "https" {
			return fail("direct TLS requires an HTTPS origin")
		}
		certificate, err := readDeploymentFile(options.certificateFile, 1<<20, false)
		if err != nil {
			return fail("TLS certificate unavailable or unsafe")
		}
		key, err := readDeploymentFile(options.keyFile, 1<<20, true)
		if err != nil {
			return fail("TLS private key unavailable or unsafe")
		}
		pair, err := tls.X509KeyPair(certificate, key)
		if err != nil {
			return fail("invalid TLS certificate or private key")
		}
		transport = &tls.Config{MinVersion: tls.VersionTLS12, Certificates: []tls.Certificate{pair}}
	}
	dsn := environmentURL
	if options.databaseFile != "" {
		data, err := readDeploymentFile(options.databaseFile, deploymentSecretLimit, true)
		if err != nil {
			return fail("database URL file unavailable or unsafe")
		}
		dsn = strings.TrimSuffix(strings.TrimSuffix(string(data), "\n"), "\r")
		if strings.TrimSpace(dsn) != dsn || strings.ContainsAny(dsn, "\r\n\x00") {
			return fail("invalid database URL file")
		}
	}
	if dsn == "" {
		return fail("database connection configuration is required")
	}
	if options.mode == "hardened" && validateHardenedDatabaseURL(dsn) != nil {
		return fail("hardened database transport requires explicit verify-full TLS or an absolute local Unix socket")
	}
	return dsn, transport, nil
}

// Hardened deployments use one explicit URI endpoint, without service or multihost indirection.
func validateHardenedDatabaseURL(dsn string) error {
	invalid := errors.New("unsafe database transport")
	u, err := url.Parse(dsn)
	if err != nil || (u.Scheme != "postgres" && u.Scheme != "postgresql") || u.Fragment != "" {
		return invalid
	}
	query, err := url.ParseQuery(u.RawQuery)
	if err != nil {
		return invalid
	}
	for key, values := range query {
		if len(values) != 1 || key == "service" || key == "servicefile" || key == "ssl" {
			return invalid
		}
	}
	if strings.Contains(u.Host, ",") {
		return invalid
	}
	host := u.Hostname()
	if explicit, ok := query["host"]; ok {
		if host != "" {
			return invalid
		}
		host = explicit[0]
	}
	if host == "" || strings.Contains(host, ",") {
		return invalid
	}
	socket := filepath.IsAbs(host)
	if !socket && query.Get("sslmode") != "verify-full" {
		return invalid
	}
	if socket && query.Get("sslmode") != "disable" {
		return invalid
	}
	cfg, err := pgconn.ParseConfig(dsn)
	if err != nil || cfg.Host != host || len(cfg.Fallbacks) != 0 {
		return invalid
	}
	if socket {
		if cfg.TLSConfig != nil {
			return invalid
		}
	} else if cfg.TLSConfig == nil || cfg.TLSConfig.InsecureSkipVerify || cfg.TLSConfig.ServerName != host {
		return invalid
	}
	return nil
}
