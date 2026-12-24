package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/azharyoosuf/auditproof/internal/publication"
	"github.com/azharyoosuf/auditproof/internal/signer"
)

func retainedCLIFixture(t *testing.T) ([]string, []byte) {
	t.Helper()
	const dir = "../../internal/financeevidence/testdata/"
	sha, err := os.ReadFile(dir + "policy.sha256")
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(dir + "bundle.json")
	if err != nil {
		t.Fatal(err)
	}
	var wrapper struct {
		Evidence json.RawMessage `json:"evidence"`
	}
	if err := json.Unmarshal(raw, &wrapper); err != nil {
		t.Fatal(err)
	}
	dirPath, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dirPath, "evidence.json")
	if err := os.WriteFile(path, wrapper.Evidence, 0600); err != nil {
		t.Fatal(err)
	}
	return []string{"--bundle", path, "--tenant", "synthetic-finance-evidence", "--keyring", dir + "keyring.json", "--policy-sha", strings.TrimSpace(string(sha)), "--min-sequence", "7"}, wrapper.Evidence
}

func TestRetainedCLILegacyPreserved(t *testing.T) {
	args, raw := retainedCLIFixture(t)
	var out bytes.Buffer
	if err := verifyRetainedOutput(context.Background(), args, &out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "historical retained events") {
		t.Fatal("missing verified output")
	}
	if err := os.WriteFile(args[1], append(raw, []byte(" {}")...), 0600); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	if err := verifyRetainedOutput(context.Background(), args, &out); err == nil || out.Len() != 0 {
		t.Fatal("trailing input accepted")
	}
}

func TestRetainedCLIStreamConfiguration(t *testing.T) {
	args, _ := retainedCLIFixture(t)
	for _, flags := range [][]string{
		{"--format", "auto"}, {"--max-events", "10000"}, {"--max-bytes", "67108864"},
		{"--format", "stream-v1", "--max-events", "0"},
		{"--format", "stream-v1", "--max-events", "1000001"},
		{"--format", "stream-v1", "--max-bytes", "0"},
		{"--format", "stream-v1", "--max-bytes", "1073741825"},
	} {
		var out bytes.Buffer
		err := verifyRetainedOutput(context.Background(), append(append([]string(nil), args...), flags...), &out)
		if err == nil || err.Error() != "invalid retained verification configuration" || out.Len() != 0 {
			t.Fatalf("invalid configuration accepted: %v (%v)", flags, err)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	var out bytes.Buffer
	if err := verifyRetainedOutput(ctx, args, &out); err == nil || out.Len() != 0 {
		t.Fatal("canceled verification accepted")
	}
}

func TestRetainedCLIStreamRejectsUnsafeInput(t *testing.T) {
	args, _ := retainedCLIFixture(t)
	args = append(args, "--format", "stream-v1")
	original := args[1]
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "linked")
	if err := os.Symlink(original, link); err != nil {
		t.Fatal(err)
	}
	ancestor := filepath.Join(dir, "ancestor")
	if err := os.Symlink(filepath.Dir(original), ancestor); err != nil {
		t.Fatal(err)
	}
	empty := filepath.Join(dir, "empty")
	if err := os.WriteFile(empty, nil, 0600); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{link, filepath.Join(ancestor, filepath.Base(original)), dir, empty, filepath.Join(dir, "absent"), original} {
		bad := append([]string(nil), args...)
		bad[1] = path
		var out bytes.Buffer
		err := verifyRetainedOutput(context.Background(), bad, &out)
		if err == nil || out.Len() != 0 || strings.Contains(err.Error(), path) {
			t.Fatalf("unsafe or non-stream input accepted/leaked: %s (%v)", path, err)
		}
	}
}

func TestRetainedCLIStreamSignedFixture(t *testing.T) {
	args, raw := retainedCLIFixture(t)
	var bundle publication.Bundle
	if err := json.Unmarshal(raw, &bundle); err != nil {
		t.Fatal(err)
	}
	ring, err := signer.LoadKeyring(args[5], args[7])
	if err != nil {
		t.Fatal(err)
	}
	var wire bytes.Buffer
	encoder, err := publication.NewStreamEncoder(context.Background(), &wire, bundle.Accepted, bundle.TenantID, ring, 7, publication.DefaultStreamLimits())
	if err != nil {
		t.Fatal(err)
	}
	for _, event := range bundle.Events {
		if err := encoder.WriteEvent(event); err != nil {
			t.Fatal(err)
		}
	}
	if err := encoder.Finish(); err != nil {
		t.Fatal(err)
	}
	args = append(args, "--format", "stream-v1")
	stream := append([]byte(nil), wire.Bytes()...)
	if err := os.WriteFile(args[1], stream, 0600); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := verifyRetainedOutput(context.Background(), args, &out); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(out.String(), fmt.Sprintf("Verified %d historical retained events.", len(bundle.Events))) {
		t.Fatal("incorrect verified count")
	}
	// Boundaries accept the exact encoded size and event count.
	exact := append(append([]string(nil), args...), "--max-events", strconv.Itoa(len(bundle.Events)), "--max-bytes", strconv.Itoa(len(stream)))
	out.Reset()
	if err := verifyRetainedOutput(context.Background(), exact, &out); err != nil {
		t.Fatal(err)
	}
	for _, flags := range [][]string{{"--min-sequence", "8"}, {"--tenant", "wrong"}, {"--policy-sha", strings.Repeat("0", 64)}, {"--max-events", strconv.Itoa(len(bundle.Events) - 1)}, {"--max-bytes", strconv.Itoa(len(stream) - 1)}} {
		out.Reset()
		if err := verifyRetainedOutput(context.Background(), append(append([]string(nil), args...), flags...), &out); err == nil || out.Len() != 0 {
			t.Fatalf("bad expectation accepted: %v", flags)
		}
	}
	lines := bytes.SplitAfter(stream, []byte("\n"))
	noTrailer := bytes.Join(lines[:len(lines)-2], nil)
	for _, bad := range [][]byte{noTrailer, append(append([]byte(nil), stream...), []byte("{}\n")...), append(append([]byte(nil), stream...), '\n'), bytes.Replace(stream, []byte(`"stream_sha256":"`), []byte(`"stream_sha256":"0`), 1)} {
		if err := os.WriteFile(args[1], bad, 0600); err != nil {
			t.Fatal(err)
		}
		out.Reset()
		if err := verifyRetainedOutput(context.Background(), args, &out); err == nil || out.Len() != 0 {
			t.Fatal("incomplete/corrupt/trailing stream emitted success")
		}
	}
}
