package ledger

import (
	"context"
	"encoding/json"
	"fmt"
	"time"
)

// MaxExportPageEvents bounds short keyset reads independently of total history.
const MaxExportPageEvents = 64

// ExportPage reads only a pinned signed prefix. The query and its connection
// are closed before returning so slow consumers cannot pin a transaction.
// Callers must verify contiguous sequences and the full checkpoint commitment.
func (s *Store) ExportPage(ctx context.Context, tenant string, after, through int64, limit int) ([]Event, error) {
	if err := ValidateTenant(tenant); err != nil {
		return nil, err
	}
	if after < 0 || through < after || limit < 1 || limit > MaxExportPageEvents {
		return nil, ErrInvalidInput
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	release, err := s.acquireStreamSlot(ctx)
	if err != nil {
		return nil, err
	}
	defer release()
	rows, err := s.pool.Query(ctx, `SELECT tenant_id, sequence, event_id, actor, action, resource, occurred_at,
 CASE WHEN octet_length(data)<=65536 THEN data ELSE NULL END, hash_chain
 FROM auditproof.events WHERE tenant_id=$1 AND sequence>$2 AND sequence<=$3 ORDER BY sequence LIMIT $4`, tenant, after, through, limit)
	if err != nil {
		return nil, fmt.Errorf("read export page: %w", err)
	}
	defer rows.Close()
	events := make([]Event, 0, limit)
	for rows.Next() {
		var e Event
		var data string
		if err := rows.Scan(&e.TenantID, &e.Sequence, &e.ID, &e.Actor, &e.Action, &e.Resource, &e.OccurredAt, &data, &e.HashChain); err != nil {
			return nil, fmt.Errorf("scan export page: %w", err)
		}
		e.Data = json.RawMessage(data)
		events = append(events, e)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read export page: %w", err)
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return events, nil
}
