package finance

import (
	"bytes"
	"encoding/csv"
	"strconv"
	"unicode"
	"unicode/utf8"
)

// ImportError identifies a failed check without exposing source cell values.
// Row is the physical CSV line (header = 1); zero denotes a file-level error.
type ImportError struct {
	Row   int    `json:"row"`
	Field string `json:"field"`
	Code  string `json:"code"`
}

type ImportPreview struct {
	ParserVersion  string        `json:"parser_version"`
	SourceType     string        `json:"source_type"`
	OriginalSHA256 string        `json:"original_sha256"`
	TotalPaise     string        `json:"total_paise"`
	Rows           []SourceRow   `json:"rows"`
	RowCount       int           `json:"row_count"`
	ErrorCount     int           `json:"error_count"`
	DuplicateCount int           `json:"duplicate_count"`
	Errors         []ImportError `json:"errors"`
	Valid          bool          `json:"valid"`
}

// ParseCSV validates exact original bytes without modifying them. Rows and the
// total include only valid records; any error prevents whole-file acceptance.
// RowCount counts data records examined, including invalid ones. DuplicateCount
// counts repeat valid identities after their first occurrence, retaining rows.
func ParseCSV(sourceType string, original []byte) ImportPreview {
	p := ImportPreview{
		ParserVersion: "csv-v1", SourceType: sourceType,
		OriginalSHA256: Digest(original), TotalPaise: "0",
		Rows: []SourceRow{}, Errors: []ImportError{},
	}
	add := func(row int, field, code string) {
		p.ErrorCount++
		if len(p.Errors) < 100 {
			p.Errors = append(p.Errors, ImportError{Row: row, Field: field, Code: code})
		}
	}
	if len(original) > MaxOriginalBytes {
		add(0, "file", "file_too_large")
		return p
	}
	var header string
	switch sourceType {
	case "invoice":
		header = "invoice_id,party_id,invoice_date,amount,currency"
	case "payment":
		header = "payment_id,invoice_id,party_id,payment_date,amount,currency"
	default:
		add(0, "source_type", "invalid_source_type")
		return p
	}
	if !utf8.Valid(original) {
		add(0, "file", "invalid_utf8")
		return p
	}
	input := bytes.TrimPrefix(original, []byte{0xef, 0xbb, 0xbf})
	// Frame physical lines ourselves: encoding/csv silently skips empty lines
	// and accepts quoted newlines, both forbidden by this version's contract.
	lines := bytes.Split(input, []byte{'\n'})
	physicalLineCount := len(lines)
	if len(input) > 0 && input[len(input)-1] == '\n' {
		lines = lines[:len(lines)-1]
	}
	names := bytes.Split([]byte(header), []byte{','})
	seen := make(map[string]bool)
	var total int64
	for i, line := range lines {
		row := i + 1
		if i > 0 {
			p.RowCount++
			if p.RowCount > MaxSourceRows {
				add(row, "record", "too_many_rows")
				break
			}
		}
		// Strip CR only as part of an actual CRLF, never a bare final CR.
		if i < physicalLineCount-1 && len(line) > 0 && line[len(line)-1] == '\r' {
			line = line[:len(line)-1]
		}
		if len(line) == 0 {
			add(row, "record", "blank_record")
			continue
		}
		if bytes.ContainsRune(line, '\r') {
			add(row, "record", "invalid_line_break")
			break
		}
		r := csv.NewReader(bytes.NewReader(line))
		r.FieldsPerRecord = -1
		fields, err := r.Read()
		if err != nil {
			add(row, "record", "invalid_csv")
			break
		}
		if i == 0 {
			if len(fields) != len(names) {
				add(row, "header", "invalid_header")
				break
			}
			for j, field := range fields {
				if field != string(names[j]) {
					add(row, "header", "invalid_header")
					break
				}
			}
			if p.ErrorCount > 0 {
				break
			}
			continue
		}
		if len(fields) != len(names) {
			add(row, "record", "field_count")
			continue
		}
		before := p.ErrorCount
		for j, field := range fields {
			name := string(names[j])
			if len(field) > 128 {
				add(row, name, "field_too_long")
				continue
			}
			control := false
			for _, c := range field {
				if unicode.IsControl(c) {
					control = true
					break
				}
			}
			if control {
				add(row, name, "control_character")
				continue
			}
			switch name {
			case "invoice_id", "payment_id", "party_id":
				if !(sourceType == "payment" && name == "invoice_id" && field == "") && !businessID.MatchString(field) {
					add(row, name, "invalid_id")
				}
			case "invoice_date", "payment_date":
				if !date(field) {
					add(row, name, "invalid_date")
				}
			case "amount":
				if _, ok := amount(field); !ok {
					add(row, name, "invalid_amount")
				}
			case "currency":
				if field != "INR" {
					add(row, name, "invalid_currency")
				}
			}
		}
		if p.ErrorCount != before {
			continue
		}
		v := SourceRow{Ordinal: i}
		if sourceType == "invoice" {
			v.InvoiceID, v.PartyID, v.Date, v.OriginalAmount = fields[0], fields[1], fields[2], fields[3]
		} else {
			v.PaymentID, v.InvoiceID, v.PartyID, v.Date, v.OriginalAmount = fields[0], fields[1], fields[2], fields[3], fields[4]
		}
		n, _ := amount(v.OriginalAmount)
		if total > MaxTotalPaise-n {
			add(row, "amount", "total_overflow")
			continue
		}
		total += n
		v.AmountPaise = strconv.FormatInt(n, 10)
		key := v.PaymentID
		if sourceType == "invoice" {
			key = v.PartyID + "\x00" + v.InvoiceID
		}
		if seen[key] {
			p.DuplicateCount++
		}
		seen[key] = true
		p.Rows = append(p.Rows, v)
	}
	p.TotalPaise = strconv.FormatInt(total, 10)
	p.Valid = p.ErrorCount == 0
	return p
}
