package vault

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials/stscreds"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"
	"github.com/aws/aws-sdk-go-v2/service/sts"
	"github.com/aws/smithy-go/logging"
	smithyhttp "github.com/aws/smithy-go/transport/http"
)

const maxObjectBytes = 2 << 20
const operationTimeout = 30 * time.Second

type vaultClient struct {
	config Config
	s3     *s3.Client
	sts    *sts.Client
	role   string
	now    func() time.Time
}
type Publisher struct{ client *vaultClient }
type Verifier struct{ client *vaultClient }

func productionClient(ctx context.Context, c Config, role string) (*vaultClient, error) {
	if validateConfig(c) != nil {
		return nil, ErrInvalid
	}
	ctx, cancel := context.WithTimeout(ctx, operationTimeout)
	defer cancel()
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.TLSClientConfig = &tls.Config{MinVersion: tls.VersionTLS12}
	transport.MaxResponseHeaderBytes = 64 << 10
	httpClient := &http.Client{Transport: boundedTransport{transport}, Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	cfg, err := awsconfig.LoadDefaultConfig(ctx, awsconfig.WithRegion(c.Region), awsconfig.WithSharedConfigProfile(c.Profile), awsconfig.WithHTTPClient(httpClient), awsconfig.WithRetryMaxAttempts(2), awsconfig.WithLogger(logging.Nop{}),
		awsconfig.WithAssumeRoleCredentialOptions(func(o *stscreds.AssumeRoleOptions) {
			if client, ok := o.Client.(*sts.Client); ok {
				o.Client = pinnedCredentialSTS(client, c.Region, httpClient)
			}
		}),
		awsconfig.WithWebIdentityRoleCredentialOptions(func(o *stscreds.WebIdentityRoleOptions) {
			if client, ok := o.Client.(*sts.Client); ok {
				o.Client = pinnedCredentialSTS(client, c.Region, httpClient)
			}
		}))
	if err != nil {
		return nil, ErrUnavailable
	}
	// These explicit SDK service options override both environment and profile
	// endpoint URLs. No production caller can supply a different S3/STS endpoint.
	sc := s3.NewFromConfig(cfg, func(o *s3.Options) {
		o.BaseEndpoint = aws.String("https://s3." + c.Region + ".amazonaws.com")
		o.RetryMaxAttempts = 2
		o.UsePathStyle = false
	})
	tc := sts.NewFromConfig(cfg, func(o *sts.Options) {
		o.BaseEndpoint = aws.String("https://sts." + c.Region + ".amazonaws.com")
		o.RetryMaxAttempts = 2
	})
	return &vaultClient{config: c, s3: sc, sts: tc, role: role, now: time.Now}, nil
}
func NewPublisher(ctx context.Context, c Config) (*Publisher, error) {
	v, err := productionClient(ctx, c, c.PublisherRole)
	if err != nil {
		return nil, err
	}
	return &Publisher{client: v}, nil
}
func NewVerifier(ctx context.Context, c Config) (*Verifier, error) {
	v, err := productionClient(ctx, c, c.VerifierRole)
	if err != nil {
		return nil, err
	}
	return &Verifier{client: v}, nil
}
func (p *Publisher) Preflight(ctx context.Context) error {
	if p == nil || p.client == nil {
		return ErrInvalid
	}
	return p.client.preflight(ctx)
}
func (v *Verifier) Preflight(ctx context.Context) error {
	if v == nil || v.client == nil {
		return ErrInvalid
	}
	return v.client.preflight(ctx)
}
func (c *vaultClient) preflight(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, operationTimeout)
	defer cancel()
	identity, err := c.sts.GetCallerIdentity(ctx, &sts.GetCallerIdentityInput{})
	if err != nil {
		return unavailable(ctx)
	}
	if !validRoleIdentity(aws.ToString(identity.Account), aws.ToString(identity.Arn), c.config, c.role) {
		return ErrUnverified
	}
	owner := aws.String(c.config.OwnerAccount)
	bucket := aws.String(c.config.Bucket)
	versioning, err := c.s3.GetBucketVersioning(ctx, &s3.GetBucketVersioningInput{Bucket: bucket, ExpectedBucketOwner: owner})
	if err != nil {
		return unavailable(ctx)
	}
	if versioning.Status != types.BucketVersioningStatusEnabled {
		return ErrUnverified
	}
	lock, err := c.s3.GetObjectLockConfiguration(ctx, &s3.GetObjectLockConfigurationInput{Bucket: bucket, ExpectedBucketOwner: owner})
	if err != nil {
		return unavailable(ctx)
	}
	if lock.ObjectLockConfiguration == nil || lock.ObjectLockConfiguration.ObjectLockEnabled != types.ObjectLockEnabledEnabled {
		return ErrUnverified
	}
	public, err := c.s3.GetPublicAccessBlock(ctx, &s3.GetPublicAccessBlockInput{Bucket: bucket, ExpectedBucketOwner: owner})
	if err != nil {
		return unavailable(ctx)
	}
	b := public.PublicAccessBlockConfiguration
	if b == nil || !aws.ToBool(b.BlockPublicAcls) || !aws.ToBool(b.BlockPublicPolicy) || !aws.ToBool(b.IgnorePublicAcls) || !aws.ToBool(b.RestrictPublicBuckets) {
		return ErrUnverified
	}
	ownership, err := c.s3.GetBucketOwnershipControls(ctx, &s3.GetBucketOwnershipControlsInput{Bucket: bucket, ExpectedBucketOwner: owner})
	if err != nil {
		return unavailable(ctx)
	}
	if ownership.OwnershipControls == nil || len(ownership.OwnershipControls.Rules) != 1 || ownership.OwnershipControls.Rules[0].ObjectOwnership != types.ObjectOwnershipBucketOwnerEnforced {
		return ErrUnverified
	}
	encryption, err := c.s3.GetBucketEncryption(ctx, &s3.GetBucketEncryptionInput{Bucket: bucket, ExpectedBucketOwner: owner})
	if err != nil {
		return unavailable(ctx)
	}
	if encryption.ServerSideEncryptionConfiguration == nil || len(encryption.ServerSideEncryptionConfiguration.Rules) != 1 {
		return ErrUnverified
	}
	rule := encryption.ServerSideEncryptionConfiguration.Rules[0]
	def := rule.ApplyServerSideEncryptionByDefault
	if def == nil || def.SSEAlgorithm != types.ServerSideEncryptionAwsKms || aws.ToString(def.KMSMasterKeyID) != c.config.KMSKeyARN || aws.ToBool(rule.BucketKeyEnabled) {
		return ErrUnverified
	}
	return nil
}
func unavailable(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("%w: %w", ErrUnavailable, err)
	}
	return ErrUnavailable
}
func validUntil(t time.Time, now time.Time) bool {
	return !t.IsZero() && t.Year() <= 9999 && t.Unix() >= 0 && t.Location() == time.UTC && t.Nanosecond() == 0 && t.After(now)
}
func validVersion(s string) bool { return s != "null" && safeText(s, 1024) }
func checksum(sha string) string {
	if len(sha) != 64 {
		return ""
	}
	b, err := hex.DecodeString(sha)
	if err != nil || len(b) != 32 {
		return ""
	}
	return base64.StdEncoding.EncodeToString(b)
}
func status(err error) int {
	var response *smithyhttp.ResponseError
	if errors.As(err, &response) {
		return response.HTTPStatusCode()
	}
	return 0
}
func (p *Publisher) Publish(ctx context.Context, a Artifact, until time.Time) (Reference, error) {
	if p == nil || p.client == nil {
		return Reference{}, ErrInvalid
	}
	c := p.client
	ctx, cancel := context.WithTimeout(ctx, operationTimeout)
	defer cancel()
	if !validUntil(until, c.now()) {
		return Reference{}, ErrInvalid
	}
	// Prepare enforces the byte limit before taking its owned snapshot.
	prepared, err := Prepare(a.Kind, c.config.TenantID, a.Bytes, a.SHA256)
	if err != nil || prepared.TenantID != a.TenantID || prepared.Identity != a.Identity {
		return Reference{}, ErrInvalid
	}
	key, err := ObjectKey(c.config, prepared)
	if err != nil {
		return Reference{}, ErrInvalid
	}
	if err = c.preflight(ctx); err != nil {
		return Reference{}, err
	}
	output, putErr := c.s3.PutObject(ctx, &s3.PutObjectInput{Bucket: aws.String(c.config.Bucket), Key: aws.String(key), ExpectedBucketOwner: aws.String(c.config.OwnerAccount), IfNoneMatch: aws.String("*"), Body: bytes.NewReader(prepared.Bytes), ContentLength: aws.Int64(int64(len(prepared.Bytes))), ContentType: aws.String("application/json"), ObjectLockMode: types.ObjectLockModeCompliance, ObjectLockRetainUntilDate: aws.Time(until), ServerSideEncryption: types.ServerSideEncryptionAwsKms, SSEKMSKeyId: aws.String(c.config.KMSKeyARN), BucketKeyEnabled: aws.Bool(false), ChecksumAlgorithm: types.ChecksumAlgorithmSha256, ChecksumSHA256: aws.String(checksum(prepared.SHA256))})
	version := ""
	if putErr == nil && output != nil {
		version = aws.ToString(output.VersionId)
	}
	if putErr != nil && status(putErr) != 412 && status(putErr) != 0 && status(putErr) < 500 {
		return Reference{}, unavailable(ctx)
	}
	if ctx.Err() != nil {
		return Reference{}, unavailable(ctx)
	}
	if !validVersion(version) {
		// HEAD discovers a candidate version only. Every success still reads and
		// verifies the candidate through a version-specific GET and retention query.
		head, err := c.s3.HeadObject(ctx, &s3.HeadObjectInput{Bucket: aws.String(c.config.Bucket), Key: aws.String(key), ExpectedBucketOwner: aws.String(c.config.OwnerAccount)})
		if err != nil {
			return Reference{}, unavailable(ctx)
		}
		if aws.ToBool(head.DeleteMarker) || !validVersion(aws.ToString(head.VersionId)) {
			return Reference{}, ErrUnverified
		}
		version = aws.ToString(head.VersionId)
	}
	ref := Reference{Format: ReferenceFormat, Region: c.config.Region, OwnerAccount: c.config.OwnerAccount, Bucket: c.config.Bucket, Key: key, VersionID: version, TenantID: c.config.TenantID, Kind: prepared.Kind, Identity: prepared.Identity, SHA256: prepared.SHA256, RetainUntil: until, KMSKeyARN: c.config.KMSKeyARN}
	_, actualUntil, err := c.verifyVersion(ctx, ref, prepared.SHA256, until)
	if err != nil {
		if putErr != nil && errors.Is(err, ErrUnverified) {
			return Reference{}, ErrConflict
		}
		return Reference{}, err
	}
	ref.RetainUntil = actualUntil
	return ref, nil
}
func (v *Verifier) Verify(ctx context.Context, r Reference, expected string, minimum time.Time) ([]byte, error) {
	if v == nil || v.client == nil {
		return nil, ErrInvalid
	}
	c := v.client
	ctx, cancel := context.WithTimeout(ctx, operationTimeout)
	defer cancel()
	if !c.referenceMatches(r, expected, minimum) {
		return nil, ErrInvalid
	}
	if err := c.preflight(ctx); err != nil {
		return nil, err
	}
	body, _, err := c.verifyVersion(ctx, r, expected, minimum)
	return body, err
}
func (c *vaultClient) referenceMatches(r Reference, expected string, minimum time.Time) bool {
	if _, err := EncodeReference(r); err != nil {
		return false
	}
	if r.Region != c.config.Region || r.OwnerAccount != c.config.OwnerAccount || r.Bucket != c.config.Bucket || r.KMSKeyARN != c.config.KMSKeyARN || r.TenantID != c.config.TenantID || r.SHA256 != expected || !validUntil(minimum, c.now()) || !validUntil(r.RetainUntil, c.now()) {
		return false
	}
	key := c.config.Prefix + "/v1/" + base64.RawURLEncoding.EncodeToString([]byte(c.config.TenantID)) + "/" + r.Kind + "/" + r.Identity + ".json"
	return r.Key == key && validVersion(r.VersionID)
}
func (c *vaultClient) verifyVersion(ctx context.Context, r Reference, expected string, minimum time.Time) ([]byte, time.Time, error) {
	if !c.referenceMatches(r, expected, minimum) {
		return nil, time.Time{}, ErrInvalid
	}
	out, err := c.s3.GetObject(ctx, &s3.GetObjectInput{Bucket: aws.String(c.config.Bucket), Key: aws.String(r.Key), VersionId: aws.String(r.VersionID), ExpectedBucketOwner: aws.String(c.config.OwnerAccount), ChecksumMode: types.ChecksumModeEnabled})
	if err != nil {
		return nil, time.Time{}, unavailable(ctx)
	}
	if out.Body == nil {
		return nil, time.Time{}, ErrUnverified
	}
	defer out.Body.Close()
	if aws.ToBool(out.DeleteMarker) || aws.ToString(out.VersionId) != r.VersionID || out.ServerSideEncryption != types.ServerSideEncryptionAwsKms || aws.ToString(out.SSEKMSKeyId) != c.config.KMSKeyARN || aws.ToBool(out.BucketKeyEnabled) || aws.ToString(out.ChecksumSHA256) != checksum(expected) || out.ContentLength == nil || *out.ContentLength < 1 || *out.ContentLength > maxObjectBytes || aws.ToString(out.ContentType) != "application/json" {
		return nil, time.Time{}, ErrUnverified
	}
	body, err := io.ReadAll(io.LimitReader(out.Body, maxObjectBytes+1))
	if err != nil {
		if ctx.Err() != nil {
			return nil, time.Time{}, unavailable(ctx)
		}
		return nil, time.Time{}, ErrUnverified
	}
	if len(body) > maxObjectBytes || int64(len(body)) != *out.ContentLength {
		return nil, time.Time{}, ErrUnverified
	}
	sum := sha256.Sum256(body)
	if hex.EncodeToString(sum[:]) != expected {
		return nil, time.Time{}, ErrUnverified
	}
	artifact, err := Prepare(r.Kind, c.config.TenantID, body, expected)
	if err != nil || artifact.Identity != r.Identity {
		return nil, time.Time{}, ErrUnverified
	}
	key, err := ObjectKey(c.config, artifact)
	if err != nil || key != r.Key {
		return nil, time.Time{}, ErrUnverified
	}
	retention, err := c.s3.GetObjectRetention(ctx, &s3.GetObjectRetentionInput{Bucket: aws.String(c.config.Bucket), Key: aws.String(r.Key), VersionId: aws.String(r.VersionID), ExpectedBucketOwner: aws.String(c.config.OwnerAccount)})
	if err != nil {
		return nil, time.Time{}, unavailable(ctx)
	}
	if retention.Retention == nil || retention.Retention.Mode != types.ObjectLockRetentionModeCompliance || retention.Retention.RetainUntilDate == nil {
		return nil, time.Time{}, ErrUnverified
	}
	actual := *retention.Retention.RetainUntilDate
	if !validUntil(actual, c.now()) || actual.Before(minimum) || actual.Before(r.RetainUntil) {
		return nil, time.Time{}, ErrUnverified
	}
	return body, actual, nil
}

// Bound service metadata and object responses before the SDK reads them. The
// object verifier applies its own exact 2MiB/body-length limit as well.
type boundedTransport struct{ base http.RoundTripper }

func (t boundedTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	out, err := t.base.RoundTrip(r)
	if err != nil {
		return nil, err
	}
	const maxResponse = maxObjectBytes + 65536
	if out.ContentLength > maxResponse {
		if out.Body != nil {
			out.Body.Close()
		}
		return nil, errors.New("vault response exceeds limit")
	}
	if out.Body != nil {
		out.Body = &budgetBody{body: out.Body, remaining: maxResponse}
	}
	return out, nil
}

type budgetBody struct {
	body      io.ReadCloser
	remaining int64
}

func (b *budgetBody) Read(p []byte) (int, error) {
	if b.remaining == 0 {
		var extra [1]byte
		n, err := b.body.Read(extra[:])
		if n > 0 {
			return 0, errors.New("vault response exceeds limit")
		}
		return 0, err
	}
	if int64(len(p)) > b.remaining {
		p = p[:b.remaining]
	}
	n, err := b.body.Read(p)
	b.remaining -= int64(n)
	return n, err
}
func (b *budgetBody) Close() error { return b.body.Close() }

func pinnedCredentialSTS(client *sts.Client, region string, httpClient *http.Client) *sts.Client {
	options := client.Options()
	options.Region = region
	options.BaseEndpoint = aws.String("https://sts." + region + ".amazonaws.com")
	options.RetryMaxAttempts = 2
	options.HTTPClient = httpClient
	return sts.New(options)
}
