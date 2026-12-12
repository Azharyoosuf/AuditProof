package finance

import (
	"bytes"
	"encoding/json"
)

const ApprovalFormat = "auditproof-finance-approval-v1"

type ApprovalEntry struct {
	SourceType             string `json:"source_type"`
	Ordinal                int    `json:"ordinal"`
	ProposalID             string `json:"proposal_id"`
	ProposalPrincipalID    string `json:"proposal_principal_id"`
	DispositionID          string `json:"disposition_id"`
	DispositionPrincipalID string `json:"disposition_principal_id"`
	Decision               string `json:"decision"`
}
type Approval struct {
	Format           string          `json:"format"`
	TenantID         string          `json:"tenant_id"`
	ID               string          `json:"id"`
	PrincipalID      string          `json:"principal_id"`
	RunID            string          `json:"run_id"`
	RunSHA256        string          `json:"run_sha256"`
	ReviewHeadSHA256 string          `json:"review_head_sha256"`
	Reason           string          `json:"reason"`
	Entries          []ApprovalEntry `json:"entries"`
}

// EncodeApproval introduces a separate format; existing run/review bytes remain unchanged.
func EncodeApproval(a Approval) ([]byte, error) {
	if e := identity(a.Format, ApprovalFormat, a.TenantID, a.ID, a.PrincipalID); e != nil {
		return nil, e
	}
	if !validUUID(a.RunID) || !digest.MatchString(a.RunSHA256) || (a.ReviewHeadSHA256 != "" && !digest.MatchString(a.ReviewHeadSHA256)) || !reason(a.Reason) || len(a.Entries) > MaxResultRows {
		return nil, invalid("approval metadata")
	}
	a.Entries = append([]ApprovalEntry{}, a.Entries...)
	var previousType string
	previousOrdinal := 0
	for _, e := range a.Entries {
		if (e.SourceType != "invoice" && e.SourceType != "payment") || e.Ordinal < 1 || e.Ordinal > MaxSourceRows || !validUUID(e.ProposalID) || !validUUID(e.DispositionID) || !text(e.ProposalPrincipalID, 128) || !text(e.DispositionPrincipalID, 128) || a.ReviewHeadSHA256 == "" {
			return nil, invalid("approval entry")
		}
		if e.Decision != "needs_information" && e.Decision != "explained" && e.Decision != "disputed" && e.Decision != "reviewed" {
			return nil, invalid("approval decision")
		}
		if e.SourceType < previousType || (e.SourceType == previousType && e.Ordinal <= previousOrdinal) {
			return nil, invalid("approval entry order")
		}
		previousType = e.SourceType
		previousOrdinal = e.Ordinal
	}
	return marshal(a)
}
func DecodeApproval(b []byte) (Approval, error) {
	var a Approval
	if len(b) == 0 || len(b) > MaxManifestBytes {
		return a, invalid("approval size")
	}
	d := json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	if d.Decode(&a) != nil {
		return Approval{}, invalid("approval JSON")
	}
	canonical, e := EncodeApproval(a)
	if e != nil {
		return Approval{}, e
	}
	if !bytes.Equal(b, canonical) {
		return Approval{}, invalid("noncanonical approval")
	}
	return a, nil
}
