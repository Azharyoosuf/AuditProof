package httpapi

import (
	"context"
	"errors"
	"testing"

	"github.com/azharyoosuf/auditproof/internal/ledger"
)

func TestRetainedAdmissionNeverCommitsBeyondSignerSnapshotBound(t *testing.T) {
	f := retainedHTTPFixtureNew(t, 10000, 0)
	input := ledger.Input{ID: "new-event-over-bound", Actor: "actor", Action: "action", Resource: "resource", Data: []byte(`{}`)}
	check, e := f.server.retainedCheck(context.Background(), "synthetic-retained", input)
	if e != nil {
		t.Fatal(e)
	}
	if e = check(f.store.events["synthetic-retained"]); !errors.Is(e, ledger.ErrSnapshotLimit) {
		t.Fatal("new event beyond bounded signer admitted", e)
	}
	input.ID = f.store.events["synthetic-retained"][0].ID
	check, e = f.server.retainedCheck(context.Background(), "synthetic-retained", input)
	if e != nil {
		t.Fatal(e)
	}
	if e = check(f.store.events["synthetic-retained"]); e != nil {
		t.Fatal("existing-ID lookup blocked at history bound", e)
	}
}
