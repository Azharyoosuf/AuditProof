// Package publication coordinates retained commitments; SQL metadata is never
// trusted checkpoint authority and same-account custody is never independence.
package publication

import (
	"context"
	"errors"
	"time"

	"github.com/azharyoosuf/auditproof/internal/ledger"
	"github.com/azharyoosuf/auditproof/internal/receipts"
	"github.com/azharyoosuf/auditproof/internal/signer"
	"github.com/azharyoosuf/auditproof/internal/truststate"
	"github.com/azharyoosuf/auditproof/internal/vault"
)

const Format = "auditproof-retained-manifest-v1"
const BundleFormat = "auditproof-retained-export-v1"

var ErrInvalid = errors.New("invalid publication input")
var ErrTrust = errors.New("required retained trust unavailable or inconsistent")
var ErrPending = errors.New("immutable signing result pending")
var ErrConflict = errors.New("accepted publication conflicts")

type ArtifactRef struct {
	Kind      string          `json:"kind"`
	SHA256    string          `json:"sha256"`
	Reference vault.Reference `json:"reference"`
}
type Accepted struct {
	Format              string           `json:"format"`
	PreviousStateSHA256 string           `json:"previous_state_sha256"`
	State               truststate.State `json:"state"`
	Receipt             receipts.Receipt `json:"receipt"`
	Result              *signer.Result   `json:"result"`
	References          []ArtifactRef    `json:"references"`
}
type Queue interface {
	Snapshot(context.Context, string) ([]ledger.Event, error)
	Claim(context.Context, string, string, time.Duration) (ledger.PublicationLease, error)
	Complete(context.Context, ledger.PublicationLease, ledger.PublicationCompletion, func(context.Context) error) error
}
type Journal interface {
	Current(context.Context, string) (Accepted, error)
	CompareAndSwap(context.Context, string, string, Accepted) error
}
type ResultSource interface {
	Result(string, string) (signer.Result, error)
}
type CustodyVerifier interface {
	Verify(context.Context, vault.Reference, string, time.Time) ([]byte, error)
}
type Custody interface {
	CustodyVerifier
	Publish(context.Context, vault.Artifact, time.Time) (vault.Reference, error)
}
type Worker struct {
	Queue              Queue
	Journal            Journal
	Source             ResultSource
	Custody            Custody
	TenantID           string
	GenesisStateSHA256 string
	Owner              string
	Keyring            truststate.Keyring
	RetainUntil        time.Time
	LeaseTTL           time.Duration
	MaxAge             time.Duration
	MaxFutureSkew      time.Duration
	Now                func() time.Time
}
type View struct {
	// Confirm records an observation only after the caller validates policy/history.
	Confirm       func() error
	Accepted      Accepted
	Policy        truststate.Policy
	CustodyStatus string
}
type Bundle struct {
	Format   string         `json:"format"`
	TenantID string         `json:"tenant_id"`
	Events   []ledger.Event `json:"events"`
	Accepted Accepted       `json:"accepted"`
}
