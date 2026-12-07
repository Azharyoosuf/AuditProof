package vault

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/azharyoosuf/auditproof/internal/ledger"
)

type Config struct {
	Region        string `json:"region"`
	OwnerAccount  string `json:"owner_account"`
	Bucket        string `json:"bucket"`
	Prefix        string `json:"prefix"`
	KMSKeyARN     string `json:"kms_key_arn"`
	PublisherRole string `json:"publisher_role"`
	VerifierRole  string `json:"verifier_role"`
	Profile       string `json:"profile"`
	TenantID      string `json:"tenant_id"`
}

var regionPattern = regexp.MustCompile(`^(af|ap|ca|eu|il|me|mx|sa|us)-(central|east|west|north|south|northeast|northwest|southeast|southwest)-[1-9][0-9]?$`)
var accountPattern = regexp.MustCompile(`^[0-9]{12}$`)
var bucketPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{1,61}[a-z0-9]$`)
var componentPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$`)
var rolePattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9+=,.@_-]{0,63}$`)
var kmsIDPattern = regexp.MustCompile(`^([0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}|mrk-[0-9a-f]{32})$`)

func safeText(s string, n int) bool {
	if len(s) == 0 || len(s) > n || !utf8.ValidString(s) || strings.TrimSpace(s) != s {
		return false
	}
	for _, r := range s {
		if unicode.IsControl(r) {
			return false
		}
	}
	return true
}
func validateConfig(c Config) error {
	if !regionPattern.MatchString(c.Region) || !accountPattern.MatchString(c.OwnerAccount) || !bucketPattern.MatchString(c.Bucket) || !rolePattern.MatchString(c.PublisherRole) || !rolePattern.MatchString(c.VerifierRole) || c.PublisherRole == c.VerifierRole || !safeText(c.Profile, 128) || ledger.ValidateTenant(c.TenantID) != nil || len(c.Prefix) < 1 || len(c.Prefix) > 256 {
		return ErrInvalid
	}
	for _, part := range strings.Split(c.Prefix, "/") {
		if !componentPattern.MatchString(part) || strings.Contains(part, "..") {
			return ErrInvalid
		}
	}
	for _, prefix := range []string{"xn--", "sthree-", "amzn-s3-demo-"} {
		if strings.HasPrefix(c.Bucket, prefix) {
			return ErrInvalid
		}
	}
	for _, suffix := range []string{"-s3alias", "--ol-s3", "--x-s3", "--table-s3"} {
		if strings.HasSuffix(c.Bucket, suffix) {
			return ErrInvalid
		}
	}
	prefix := "arn:aws:kms:" + c.Region + ":" + c.OwnerAccount + ":key/"
	if !strings.HasPrefix(c.KMSKeyARN, prefix) || !kmsIDPattern.MatchString(strings.TrimPrefix(c.KMSKeyARN, prefix)) {
		return ErrInvalid
	}
	return nil
}
func validRoleIdentity(account, arn string, c Config, role string) bool {
	if account != c.OwnerAccount {
		return false
	}
	prefix := "arn:aws:sts::" + c.OwnerAccount + ":assumed-role/" + role + "/"
	return strings.HasPrefix(arn, prefix) && rolePattern.MatchString(strings.TrimPrefix(arn, prefix))
}
