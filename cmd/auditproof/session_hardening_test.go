package main

import (
	"context"
	"strings"
	"testing"
)

func TestSessionHardeningHTTPFlagRejectedBeforeStartup(t *testing.T) {
	err := serve(context.Background(), []string{"--origin=http://localhost", "--hsts-include-subdomains", "--config=/nonexistent/synthetic-config"})
	if err == nil || !strings.Contains(err.Error(), "HSTS includeSubDomains requires HTTPS origin") {
		t.Fatal(err)
	}
}
