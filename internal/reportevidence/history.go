package reportevidence

import "time"

type ReportSchedule struct {
	ID          string    `json:"id"`
	TenantID    string    `json:"tenant_id"`
	PrincipalID string    `json:"principal_id"`
	RequestID   string    `json:"request_id"`
	Kind        string    `json:"kind"`
	Timezone    string    `json:"timezone"`
	Anchor      string    `json:"anchor"`
	FirstFrom   string    `json:"first_from"`
	CreatedAt   time.Time `json:"created_at"`
}
type ReportCapture struct {
	ID                    string    `json:"id"`
	ScheduleID            string    `json:"schedule_id"`
	TenantID              string    `json:"tenant_id"`
	From                  string    `json:"from"`
	To                    string    `json:"to"`
	PaymentsBefore        string    `json:"payments_before"`
	Timezone              string    `json:"timezone"`
	Kind                  string    `json:"kind"`
	InvoiceSourceID       string    `json:"invoice_source_id"`
	PaymentSourceID       string    `json:"payment_source_id"`
	InvoiceManifestSHA256 string    `json:"invoice_manifest_sha256"`
	PaymentManifestSHA256 string    `json:"payment_manifest_sha256"`
	WatermarkHash         string    `json:"watermark_hash"`
	WatermarkSequence     int64     `json:"watermark_sequence"`
	CloseAt               time.Time `json:"close_at"`
	CapturedAt            time.Time `json:"captured_at"`
	MissingInput          bool      `json:"missing_input"`
}
