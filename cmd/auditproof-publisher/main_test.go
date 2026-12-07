package main

import (
	"bytes"
	"context"
	"strings"
	"testing"
)

func TestPublisherRejectsBeforeServicesOrCloud(t *testing.T) {
	t.Setenv("AUDITPROOF_PUBLISHER_DATABASE_URL", "")
	for _, args := range [][]string{nil, {"unknown"}, {"run-once", "--private-key", "forbidden"}, {"bootstrap"}, {"run-once", "--confirm-retained-writes", "--poll", "0s"}, {"run-once", "--confirm-retained-writes", "--publisher-profile", "publisher", "--tenant", "tenant-a", "--config", "missing"}} {
		var out bytes.Buffer
		if e := run(context.Background(), args, &out); e == nil || out.Len() != 0 {
			t.Fatalf("invalid CLI unexpectedly succeeded: %v", args)
		}
	}
	var out bytes.Buffer
	if e := run(context.Background(), []string{"help"}, &out); e != nil || !strings.Contains(out.String(), "No signing key or provisioning") {
		t.Fatal(e, out.String())
	}
}
