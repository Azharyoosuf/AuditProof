package vault

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/aws/retry"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/sts"
)

func testConfig() Config {
	return Config{Region: "ap-south-1", OwnerAccount: "123456789012", Bucket: "auditproof-synthetic", Prefix: "commitments", KMSKeyARN: "arn:aws:kms:ap-south-1:123456789012:key/12345678-1234-1234-1234-123456789abc", PublisherRole: "publish-role", VerifierRole: "verify-role", Profile: "synthetic", TenantID: "tenant-a"}
}
func testArtifact(t *testing.T) Artifact {
	t.Helper()
	b, e := os.ReadFile("../receipts/testdata/genesis.json")
	if e != nil {
		t.Fatal(e)
	}
	a, e := Prepare("receipt", "tenant-a", b, bodySHA(b))
	if e != nil {
		t.Fatal(e)
	}
	return a
}
func bodySHA(b []byte) string { // Use the exact independently generated receipt vector digest.
	// Test helpers derive mutated-body digests too; expected artifact values are
	// independently pinned by receipt vectors and root artifact tests.
	return fmt.Sprintf("%x", sha256Sum(b))
}
func sha256Sum(b []byte) [32]byte { return sha256.Sum256(b) }

type protocolFixture struct {
	t                 *testing.T
	mu                sync.Mutex
	config            Config
	now, until        time.Time
	body              []byte
	version           string
	role              string
	mode              string
	puts, gets, heads int
	requests          []string
	errors            []string
	lost              bool
}

func (f *protocolFixture) recordError(s string) { f.errors = append(f.errors, s) }
func (f *protocolFixture) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.requests = append(f.requests, r.Method+" "+r.URL.Path+"?"+r.URL.RawQuery)
	auth := r.Header.Get("Authorization")
	if !strings.HasPrefix(auth, "AWS4-HMAC-SHA256 Credential=AKIDSYNTHETIC/") || !strings.Contains(auth, "/"+f.config.Region+"/") {
		f.recordError("missing SDK SigV4 credential/region scope")
	}
	if r.Header.Get("X-Amz-Security-Token") != "SYNTHETIC-TOKEN" {
		f.recordError("missing synthetic session token")
	}
	if r.Method == http.MethodPost && r.URL.Path == "/" {
		b, _ := io.ReadAll(io.LimitReader(r.Body, 4097))
		if !bytes.Contains(b, []byte("Action=GetCallerIdentity")) {
			f.recordError("unexpected STS operation")
		}
		if f.mode == "blocked" {
			f.mu.Unlock()
			<-r.Context().Done()
			f.mu.Lock()
			return
		}
		if f.mode == "redirect" {
			w.Header().Set("Location", "https://untrusted.invalid")
			w.WriteHeader(http.StatusFound)
			return
		}
		if f.mode == "denied" {
			f.cloudError(w, 403, "AccessDenied")
			return
		}
		role := f.role
		if f.mode == "wrong-role" {
			role = "wrong-role"
		}
		arn := "arn:aws:sts::" + f.config.OwnerAccount + ":assumed-role/" + role + "/synthetic-session"
		if f.mode == "root-identity" {
			arn = "arn:aws:iam::" + f.config.OwnerAccount + ":root"
		}
		if f.mode == "wrong-account" {
			arn = "arn:aws:sts::999999999999:assumed-role/" + role + "/synthetic-session"
		}
		f.xml(w, `<GetCallerIdentityResponse xmlns="https://sts.amazonaws.com/doc/2011-06-15/"><GetCallerIdentityResult><Arn>`+arn+`</Arn><UserId>SYNTHETIC</UserId><Account>`+f.config.OwnerAccount+`</Account></GetCallerIdentityResult><ResponseMetadata><RequestId>synthetic</RequestId></ResponseMetadata></GetCallerIdentityResponse>`)
		return
	}
	if r.Header.Get("X-Amz-Expected-Bucket-Owner") != f.config.OwnerAccount {
		f.recordError("missing expected owner")
	}
	q := r.URL.Query()
	if r.URL.Path == "/"+f.config.Bucket {
		switch {
		case q.Has("versioning"):
			status := "Enabled"
			if f.mode == "versioning" {
				status = "Suspended"
			}
			f.xml(w, `<VersioningConfiguration xmlns="http://s3.amazonaws.com/doc/2006-03-01/"><Status>`+status+`</Status></VersioningConfiguration>`)
		case q.Has("object-lock"):
			value := "Enabled"
			if f.mode == "lock" {
				value = "Disabled"
			}
			f.xml(w, `<ObjectLockConfiguration xmlns="http://s3.amazonaws.com/doc/2006-03-01/"><ObjectLockEnabled>`+value+`</ObjectLockEnabled></ObjectLockConfiguration>`)
		case q.Has("publicAccessBlock"):
			value := "true"
			if f.mode == "public" {
				value = "false"
			}
			f.xml(w, `<PublicAccessBlockConfiguration><BlockPublicAcls>`+value+`</BlockPublicAcls><IgnorePublicAcls>true</IgnorePublicAcls><BlockPublicPolicy>true</BlockPublicPolicy><RestrictPublicBuckets>true</RestrictPublicBuckets></PublicAccessBlockConfiguration>`)
		case q.Has("ownershipControls"):
			value := "BucketOwnerEnforced"
			if f.mode == "ownership" {
				value = "ObjectWriter"
			}
			f.xml(w, `<OwnershipControls><Rule><ObjectOwnership>`+value+`</ObjectOwnership></Rule></OwnershipControls>`)
		case q.Has("encryption"):
			key := f.config.KMSKeyARN
			bucketKey := "false"
			if f.mode == "default-kms" {
				key += "-wrong"
			}
			if f.mode == "default-bucket-key" {
				bucketKey = "true"
			}
			f.xml(w, `<ServerSideEncryptionConfiguration><Rule><ApplyServerSideEncryptionByDefault><SSEAlgorithm>aws:kms</SSEAlgorithm><KMSMasterKeyID>`+key+`</KMSMasterKeyID></ApplyServerSideEncryptionByDefault><BucketKeyEnabled>`+bucketKey+`</BucketKeyEnabled></Rule></ServerSideEncryptionConfiguration>`)
		default:
			f.recordError("unexpected bucket operation")
			f.cloudError(w, 400, "InvalidRequest")
		}
		return
	}
	if !strings.HasPrefix(r.URL.Path, "/"+f.config.Bucket+"/"+f.config.Prefix+"/v1/") {
		f.recordError("object outside configured namespace")
		f.cloudError(w, 404, "NoSuchKey")
		return
	}
	switch r.Method {
	case http.MethodPut:
		f.puts++
		if f.mode == "conflict-409" {
			f.cloudError(w, 409, "ConditionalRequestConflict")
			return
		}
		for header, want := range map[string]string{"If-None-Match": "*", "X-Amz-Object-Lock-Mode": "COMPLIANCE", "X-Amz-Server-Side-Encryption": "aws:kms", "X-Amz-Server-Side-Encryption-Aws-Kms-Key-Id": f.config.KMSKeyARN, "X-Amz-Server-Side-Encryption-Bucket-Key-Enabled": "false", "Content-Type": "application/json"} {
			if r.Header.Get(header) != want {
				f.recordError("incorrect PUT " + header)
			}
		}
		if r.Header.Get("X-Amz-Object-Lock-Retain-Until-Date") != f.until.Format(time.RFC3339) {
			f.recordError("incorrect owner-selected retention")
		}
		b, e := io.ReadAll(io.LimitReader(r.Body, maxObjectBytes+1))
		if e != nil {
			f.recordError("PUT body error")
		}
		if r.Header.Get("X-Amz-Checksum-Sha256") != checksum(bodySHA(b)) {
			f.recordError("incorrect PUT SHA256 checksum")
		}
		if f.body != nil {
			f.cloudError(w, 412, "PreconditionFailed")
			return
		}
		f.body = bytes.Clone(b)
		f.version = "synthetic-version-1"
		if f.mode == "lost" && !f.lost {
			f.lost = true
			hijack, ok := w.(http.Hijacker)
			if !ok {
				f.recordError("TLS fixture cannot close response")
				return
			}
			conn, _, _ := hijack.Hijack()
			conn.Close()
			return
		}
		if f.mode != "put-no-version" {
			w.Header().Set("X-Amz-Version-Id", f.version)
		}
		w.WriteHeader(200)
	case http.MethodHead:
		f.heads++
		if f.body == nil {
			f.cloudError(w, 404, "NoSuchKey")
			return
		}
		if f.mode != "head-no-version" {
			w.Header().Set("X-Amz-Version-Id", f.version)
		}
		if f.mode == "delete-marker" {
			w.Header().Set("X-Amz-Delete-Marker", "true")
		}
		w.WriteHeader(200)
	case http.MethodGet:
		if q.Get("versionId") != f.version || f.body == nil {
			f.cloudError(w, 404, "NoSuchVersion")
			return
		}
		if q.Has("retention") {
			mode := "COMPLIANCE"
			until := f.until
			if f.mode == "governance" {
				mode = "GOVERNANCE"
			}
			if f.mode == "short" {
				until = f.until.Add(-time.Second)
			}
			if f.mode == "expired" {
				until = f.now.Add(-time.Second)
			}
			if f.mode == "no-retention" {
				f.xml(w, `<Retention/>`)
				return
			}
			f.xml(w, `<Retention><Mode>`+mode+`</Mode><RetainUntilDate>`+until.Format(time.RFC3339)+`</RetainUntilDate></Retention>`)
			return
		}
		f.gets++
		if r.Header.Get("X-Amz-Checksum-Mode") != "ENABLED" {
			f.recordError("GET checksum mode missing")
		}
		version := f.version
		kms := f.config.KMSKeyARN
		body := f.body
		check := checksum(bodySHA(body))
		bucketKey := "false"
		if f.mode == "version" {
			version = "wrong-version"
		}
		if f.mode == "kms" {
			kms += "-wrong"
		}
		if f.mode == "bucket-key" {
			bucketKey = "true"
		}
		if f.mode == "checksum" {
			check = checksum(strings.Repeat("0", 64))
		}
		if f.mode == "body" {
			body = []byte(`{"wrong":"body"}`)
		}
		if f.mode == "oversize" {
			body = bytes.Repeat([]byte{'x'}, maxObjectBytes+1)
		}
		w.Header().Set("X-Amz-Version-Id", version)
		w.Header().Set("X-Amz-Server-Side-Encryption", "aws:kms")
		w.Header().Set("X-Amz-Server-Side-Encryption-Aws-Kms-Key-Id", kms)
		w.Header().Set("X-Amz-Server-Side-Encryption-Bucket-Key-Enabled", bucketKey)
		w.Header().Set("X-Amz-Checksum-Sha256", check)
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Content-Length", fmt.Sprint(len(body)))
		w.Write(body)
	default:
		f.recordError("unexpected object mutation")
		f.cloudError(w, 400, "InvalidRequest")
	}
}
func (f *protocolFixture) xml(w http.ResponseWriter, s string) {
	w.Header().Set("Content-Type", "application/xml")
	io.WriteString(w, s)
}
func (f *protocolFixture) cloudError(w http.ResponseWriter, code int, kind string) {
	w.Header().Set("Content-Type", "application/xml")
	w.WriteHeader(code)
	io.WriteString(w, `<Error><Code>`+kind+`</Code><Message>synthetic service payload must not escape</Message><RequestId>synthetic</RequestId></Error>`)
}
func newProtocolFixture(t *testing.T) (*protocolFixture, *Publisher, *Verifier) {
	t.Helper()
	f := &protocolFixture{t: t, config: testConfig(), now: time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC), role: "publish-role"}
	f.until = f.now.Add(24 * time.Hour)
	server := httptest.NewTLSServer(f)
	t.Cleanup(server.Close)
	httpClient := server.Client()
	httpClient.Timeout = time.Second
	httpClient.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	transport := httpClient.Transport.(*http.Transport).Clone()
	transport.TLSClientConfig.MinVersion = tls.VersionTLS12
	httpClient.Transport = boundedTransport{transport}
	cfg := aws.Config{Region: f.config.Region, Credentials: credentials.NewStaticCredentialsProvider("AKIDSYNTHETIC", "SYNTHETIC-SECRET-NOT-LIVE", "SYNTHETIC-TOKEN"), HTTPClient: httpClient, Retryer: func() aws.Retryer {
		return retry.NewStandard(func(o *retry.StandardOptions) { o.MaxAttempts = 2; o.MaxBackoff = 10 * time.Millisecond })
	}}
	sc := s3.NewFromConfig(cfg, func(o *s3.Options) { o.BaseEndpoint = aws.String(server.URL); o.UsePathStyle = true })
	tc := sts.NewFromConfig(cfg, func(o *sts.Options) { o.BaseEndpoint = aws.String(server.URL) })
	pub := &Publisher{client: &vaultClient{config: f.config, s3: sc, sts: tc, role: f.config.PublisherRole, now: func() time.Time { return f.now }}}
	ver := &Verifier{client: &vaultClient{config: f.config, s3: sc, sts: tc, role: f.config.VerifierRole, now: func() time.Time { return f.now }}}
	t.Cleanup(func() {
		f.mu.Lock()
		defer f.mu.Unlock()
		if len(f.errors) > 0 {
			t.Errorf("protocol fixture invariant failures: %v", f.errors)
		}
	})
	return f, pub, ver
}
func TestSDKPublishReadReplayLostResponseAndReadOnlyVerifier(t *testing.T) {
	for _, mode := range []string{"", "lost", "put-no-version"} {
		t.Run(mode, func(t *testing.T) {
			f, pub, ver := newProtocolFixture(t)
			f.mode = mode
			a := testArtifact(t)
			ref, e := pub.Publish(context.Background(), a, f.until)
			if e != nil {
				t.Fatal(e)
			}
			if ref.VersionID != f.version || !ref.RetainUntil.Equal(f.until) {
				t.Fatal("missing exact-version retention")
			}
			again, e := pub.Publish(context.Background(), a, f.until)
			if e != nil || again != ref {
				t.Fatalf("conditional replay: %v", e)
			}
			f.mu.Lock()
			puts := f.puts
			heads := f.heads
			f.role = f.config.VerifierRole
			f.mode = "delete-marker" // Latest marker must not affect an explicitly pinned version.
			f.mu.Unlock()
			body, e := ver.Verify(context.Background(), ref, a.SHA256, f.until)
			if e != nil || !bytes.Equal(body, a.Bytes) {
				t.Fatalf("version-specific reader: %v", e)
			}
			f.mu.Lock()
			defer f.mu.Unlock()
			if f.puts != puts || f.heads != heads {
				t.Fatal("verifier performed write or latest discovery")
			}
		})
	}
}
func TestSDKWeakPreflightDeniesAllWrites(t *testing.T) {
	for _, mode := range []string{"wrong-role", "wrong-account", "root-identity", "versioning", "lock", "public", "ownership", "default-kms", "default-bucket-key", "denied", "redirect"} {
		t.Run(mode, func(t *testing.T) {
			f, pub, _ := newProtocolFixture(t)
			f.mode = mode
			_, e := pub.Publish(context.Background(), testArtifact(t), f.until)
			if e == nil || strings.Contains(e.Error(), "synthetic service payload") {
				t.Fatalf("preflight failure unsanitized/accepted: %v", e)
			}
			if f.puts != 0 {
				t.Fatal("write before accepted preflight")
			}
		})
	}
}
func TestSDKWeakObjectMetadataAndRetentionNeverSucceed(t *testing.T) {
	for _, mode := range []string{"version", "kms", "bucket-key", "checksum", "body", "oversize", "governance", "short", "expired", "no-retention"} {
		t.Run(mode, func(t *testing.T) {
			f, pub, _ := newProtocolFixture(t)
			f.mode = mode
			if _, e := pub.Publish(context.Background(), testArtifact(t), f.until); !errors.Is(e, ErrUnverified) {
				t.Fatalf("weak metadata accepted/wrong error: %v", e)
			}
		})
	}
}
func TestSDKConditionalConflictAndMissingVersionRecovery(t *testing.T) {
	f, pub, _ := newProtocolFixture(t)
	a := testArtifact(t)
	f.body = []byte(`{"different":"existing identity"}`)
	f.version = "prior-version"
	if _, e := pub.Publish(context.Background(), a, f.until); !errors.Is(e, ErrConflict) {
		t.Fatalf("changed identity overwrite/conflict: %v", e)
	}
	if !bytes.Equal(f.body, []byte(`{"different":"existing identity"}`)) {
		t.Fatal("conditional conflict replaced existing version")
	}
	f.mode = "head-no-version"
	if _, e := pub.Publish(context.Background(), a, f.until); !errors.Is(e, ErrUnverified) {
		t.Fatalf("missing discovery version: %v", e)
	}
	f.mode = "delete-marker"
	if _, e := pub.Publish(context.Background(), a, f.until); !errors.Is(e, ErrUnverified) {
		t.Fatalf("delete marker discovery: %v", e)
	}
	f.mode = "conflict-409"
	before := f.puts
	if _, e := pub.Publish(context.Background(), a, f.until); !errors.Is(e, ErrUnavailable) {
		t.Fatalf("409 not retryable failure: %v", e)
	}
	if f.puts-before > 2 {
		t.Fatal("unbounded SDK attempts")
	}
}
func TestSDKCancellationAndReferenceScope(t *testing.T) {
	f, pub, ver := newProtocolFixture(t)
	a := testArtifact(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, e := pub.Publish(ctx, a, f.until); !errors.Is(e, context.Canceled) {
		t.Fatalf("cancellation: %v", e)
	}
	f.mode = "blocked"
	ctx, cancel = context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancel()
	if _, e := pub.Publish(ctx, a, f.until); !errors.Is(e, context.DeadlineExceeded) {
		t.Fatalf("deadline: %v", e)
	}
	f.mu.Lock()
	f.mode = ""
	f.mu.Unlock()
	ref, e := pub.Publish(context.Background(), a, f.until)
	if e != nil {
		t.Fatal(e)
	}
	f.mu.Lock()
	f.role = f.config.VerifierRole
	before := len(f.requests)
	f.mu.Unlock()
	for _, change := range []func(*Reference){func(r *Reference) { r.OwnerAccount = "999999999999" }, func(r *Reference) { r.Key = "elsewhere/object" }, func(r *Reference) { r.KMSKeyARN += "wrong" }, func(r *Reference) { r.VersionID = "null" }, func(r *Reference) { r.Region = "us-east-1" }, func(r *Reference) { r.TenantID = "other" }} {
		bad := ref
		change(&bad)
		if _, e = ver.Verify(context.Background(), bad, a.SHA256, f.until); !errors.Is(e, ErrInvalid) {
			t.Fatalf("untrusted reference scope: %v", e)
		}
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.requests) != before {
		t.Fatal("untrusted reference triggered I/O")
	}
}
func TestConfigurationAndProductionEndpointPinning(t *testing.T) {
	good := testConfig()
	if validateConfig(good) != nil {
		t.Fatal("valid config rejected")
	}
	for _, change := range []func(*Config){func(c *Config) { c.Region = "cn-north-1" }, func(c *Config) { c.Region = "us-gov-west-1" }, func(c *Config) { c.Bucket = "bucket.with.dots" }, func(c *Config) { c.Prefix = "../outside" }, func(c *Config) { c.Prefix = "a//b" }, func(c *Config) { c.KMSKeyARN = "arn:aws:kms:ap-south-1:123456789012:alias/bad" }, func(c *Config) { c.PublisherRole = c.VerifierRole }, func(c *Config) { c.Profile = "" }, func(c *Config) { c.OwnerAccount = "account" }, func(c *Config) { c.TenantID = "bad\ntenant" }} {
		bad := good
		change(&bad)
		if validateConfig(bad) == nil {
			t.Fatal("unsafe config accepted")
		}
	}
	dir := t.TempDir()
	configPath := filepath.Join(dir, "config")
	credentialsPath := filepath.Join(dir, "credentials")
	os.WriteFile(configPath, []byte("[profile synthetic]\nregion = ap-south-1\nendpoint_url = https://untrusted.invalid\n"), 0600)
	os.WriteFile(credentialsPath, []byte("[synthetic]\naws_access_key_id = AKIDSYNTHETIC\naws_secret_access_key = SYNTHETIC-SECRET-NOT-LIVE\n"), 0600)
	for key, value := range map[string]string{"AWS_CONFIG_FILE": configPath, "AWS_SHARED_CREDENTIALS_FILE": credentialsPath, "AWS_ENDPOINT_URL": "https://untrusted.invalid", "AWS_ENDPOINT_URL_S3": "https://untrusted.invalid", "AWS_ENDPOINT_URL_STS": "https://untrusted.invalid", "AWS_ACCESS_KEY_ID": "", "AWS_SECRET_ACCESS_KEY": "", "AWS_SESSION_TOKEN": "", "AWS_EC2_METADATA_DISABLED": "true"} {
		t.Setenv(key, value)
	}
	client, e := productionClient(context.Background(), good, good.PublisherRole)
	if e != nil {
		t.Fatal(e)
	}
	if aws.ToString(client.s3.Options().BaseEndpoint) != "https://s3.ap-south-1.amazonaws.com" || aws.ToString(client.sts.Options().BaseEndpoint) != "https://sts.ap-south-1.amazonaws.com" {
		t.Fatal("environment/profile overrode official HTTPS endpoints")
	}
	cfg := client.s3.Options()
	if cfg.RetryMaxAttempts != 2 {
		t.Fatal("SDK attempt cap missing")
	}
}

type routeOfficialToLoopback struct {
	base     http.RoundTripper
	endpoint string
	seen     []string
}

func (r *routeOfficialToLoopback) RoundTrip(req *http.Request) (*http.Response, error) {
	r.seen = append(r.seen, req.URL.String())
	local, err := url.Parse(r.endpoint)
	if err != nil {
		return nil, err
	}
	copy := req.Clone(req.Context())
	copy.URL.Scheme = local.Scheme
	copy.URL.Host = local.Host
	copy.Host = req.URL.Host
	return r.base.RoundTrip(copy)
}
func TestCredentialSTSOfficialEndpointPinning(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host != "sts.ap-south-1.amazonaws.com" {
			t.Error("credential request host not pinned")
		}
		if !strings.HasPrefix(r.Header.Get("Authorization"), "AWS4-HMAC-SHA256 Credential=AKIDSYNTHETIC/") {
			t.Error("credential STS not SDK signed")
		}
		io.WriteString(w, `<GetCallerIdentityResponse xmlns="https://sts.amazonaws.com/doc/2011-06-15/"><GetCallerIdentityResult><Arn>arn:aws:sts::123456789012:assumed-role/publish-role/session</Arn><UserId>SYNTHETIC</UserId><Account>123456789012</Account></GetCallerIdentityResult></GetCallerIdentityResponse>`)
	}))
	defer server.Close()
	client := server.Client()
	route := &routeOfficialToLoopback{base: client.Transport, endpoint: server.URL}
	client.Transport = route
	base := sts.NewFromConfig(aws.Config{Region: "us-east-1", Credentials: credentials.NewStaticCredentialsProvider("AKIDSYNTHETIC", "SYNTHETIC-NOT-LIVE", "SYNTHETIC-TOKEN"), HTTPClient: client}, func(o *sts.Options) { o.BaseEndpoint = aws.String("https://untrusted.invalid") })
	pinned := pinnedCredentialSTS(base, "ap-south-1", client)
	if _, e := pinned.GetCallerIdentity(context.Background(), &sts.GetCallerIdentityInput{}); e != nil {
		t.Fatal(e)
	}
	if len(route.seen) != 1 || !strings.HasPrefix(route.seen[0], "https://sts.ap-south-1.amazonaws.com/") {
		t.Fatal("credential endpoint redirect not overridden")
	}
}
func TestResponseBudget(t *testing.T) {
	b := &budgetBody{body: io.NopCloser(strings.NewReader("12345")), remaining: 4}
	if _, e := io.ReadAll(b); e == nil {
		t.Fatal("unbounded response body accepted")
	}
	if validUntil(time.Date(10000, 1, 1, 0, 0, 0, 0, time.UTC), time.Now()) {
		t.Fatal("non-serializable retention accepted")
	}
}
