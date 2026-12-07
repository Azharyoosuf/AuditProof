// Package truststate defines a pure accepted-trust protocol. Its artifacts do
// not authenticate their own policy or establish protected independent custody.
package truststate

import (
	"time"

	auditproof "github.com/azharyoosuf/auditproof"
	"github.com/azharyoosuf/auditproof/internal/receipts"
)

const KeyringFormat = "auditproof-keyring-v1"
const Format = "auditproof-accepted-state-v1"

type Key struct {
	ID            string `json:"id"`
	PublicKey     string `json:"public_key"`
	Status        string `json:"status"`
	FirstSequence int64  `json:"first_sequence"`
	LastSequence  int64  `json:"last_sequence"`
}
type Keyring struct {
	Format   string `json:"format"`
	Domain   string `json:"domain"`
	TenantID string `json:"tenant_id"`
	Keys     []Key  `json:"keys"`
}
type State struct {
	Format              string                `json:"format"`
	Domain              string                `json:"domain"`
	TenantID            string                `json:"tenant_id"`
	KeyringSHA256       string                `json:"keyring_sha256"`
	Keyring             Keyring               `json:"keyring"`
	Receipt             receipts.Cursor       `json:"receipt"`
	ReceiptKeySHA256    string                `json:"receipt_key_sha256"`
	Checkpoint          auditproof.Checkpoint `json:"checkpoint"`
	CheckpointSHA256    string                `json:"checkpoint_sha256"`
	CheckpointKeySHA256 string                `json:"checkpoint_key_sha256"`
}
type Policy struct {
	Keyring               Keyring
	Now                   time.Time
	MaxAge, MaxFutureSkew time.Duration
}
