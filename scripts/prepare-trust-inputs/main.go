// Command prepare-trust-inputs formats public bootstrap inputs offline.
// It does not sign, verify independent custody, or modify runtime state.
package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"io"
	"os"

	"github.com/azharyoosuf/auditproof/internal/ledger"
	"github.com/azharyoosuf/auditproof/internal/receipts"
	"github.com/azharyoosuf/auditproof/internal/truststate"
)

func main() {
	if err := run(os.Args[1:], os.Stdout); err != nil {
		_, _ = io.WriteString(os.Stderr, "prepare-trust-inputs: invalid mode, input or output; no trust established\n")
		os.Exit(1)
	}
}

func readBounded(path string, limit int64) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil || len(b) == 0 || int64(len(b)) > limit {
		return nil, errors.New("input size or read failure")
	}
	return b, nil
}

func run(args []string, out io.Writer) error {
	if len(args) == 0 {
		return errors.New("mode required: keyring, receipt or state")
	}
	f := flag.NewFlagSet("prepare-trust-inputs", flag.ContinueOnError)
	f.SetOutput(io.Discard)
	tenant := f.String("tenant", "", "operator-selected tenant for initial keyring")
	id := f.String("key-id", "", "operator-selected initial key ID")
	pub := f.String("public-key", "", "signer keygen public output only")
	input := f.String("input", "", "signer genesis/bootstrap stdout JSON envelope")
	if err := f.Parse(args[1:]); err != nil || f.NArg() != 0 {
		return errors.New("invalid flags")
	}
	var canonical []byte
	var err error
	switch args[0] {
	case "keyring":
		if *input != "" {
			return errors.New("unexpected envelope")
		}
		var b []byte
		b, err = readBounded(*pub, 128)
		if err != nil {
			return err
		}
		canonical, err = truststate.EncodeKeyring(truststate.Keyring{
			Format: truststate.KeyringFormat, Domain: ledger.Domain(*tenant), TenantID: *tenant,
			Keys: []truststate.Key{{ID: *id, PublicKey: string(bytes.TrimSuffix(b, []byte{'\n'})), Status: "active"}},
		})
	case "receipt", "state":
		if *tenant != "" || *id != "" || *pub != "" {
			return errors.New("unexpected keyring flags")
		}
		var b []byte
		b, err = readBounded(*input, 128<<10)
		if err != nil {
			return err
		}
		var envelope struct {
			Status  string          `json:"status"`
			Receipt json.RawMessage `json:"receipt"`
			State   json.RawMessage `json:"state"`
		}
		if err = json.Unmarshal(b, &envelope); err != nil {
			return err
		}
		if args[0] == "receipt" {
			if envelope.Status != "genesis_requires_independent_pin" && envelope.Status != "locally_signed_pending_custody" {
				return errors.New("not a signer bootstrap envelope")
			}
			var r receipts.Receipt
			r, err = receipts.Decode(envelope.Receipt)
			if err == nil && r.Payload.EventSequence != 0 {
				return errors.New("not genesis")
			}
			if err == nil {
				canonical, err = receipts.Encode(r)
			}
		} else {
			if envelope.Status != "locally_signed_pending_custody" {
				return errors.New("not a signer bootstrap envelope")
			}
			var state truststate.State
			state, err = truststate.Decode(envelope.State)
			if err == nil && (state.Checkpoint.Sequence != 1 || state.Checkpoint.RecordCount != 0 || state.Receipt.Sequence != 0) {
				return errors.New("not initial state")
			}
			if err == nil {
				canonical, err = truststate.Encode(state)
			}
		}
	default:
		return errors.New("unknown mode")
	}
	if err != nil {
		return err
	}
	n, err := out.Write(canonical)
	if err == nil && n != len(canonical) {
		return io.ErrShortWrite
	}
	return err
}
