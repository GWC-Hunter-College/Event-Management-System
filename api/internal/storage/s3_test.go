package storage

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
)

// newS3 signs with made-up credentials, and the settings the SDK loads by default.
// Signing happens here, so nothing calls AWS.
func newS3() *S3 {
	return NewS3(aws.Config{
		Region:                     "us-east-1",
		Credentials:                credentials.NewStaticCredentialsProvider("AKIDEXAMPLE", "secret", ""),
		RequestChecksumCalculation: aws.RequestChecksumCalculationWhenSupported,
		ResponseChecksumValidation: aws.ResponseChecksumValidationWhenSupported,
	}, "test-images")
}

func parse(t *testing.T, link string) *url.URL {
	t.Helper()
	parsed, err := url.Parse(link)
	if err != nil {
		t.Fatal(err)
	}
	return parsed
}

func want(t *testing.T, what, got, want string) {
	t.Helper()
	if got != want {
		t.Errorf("%s = %q, want %q", what, got, want)
	}
}

func TestReadURL(t *testing.T) {
	key := "events/1/images/a photo.jpg"
	link, err := ReadURL(context.Background(), newS3(), &key)
	if err != nil {
		t.Fatal(err)
	}
	got := parse(t, *link)
	want(t, "scheme", got.Scheme, "https")
	want(t, "host", got.Host, "test-images.s3.us-east-1.amazonaws.com")
	want(t, "path", got.Path, "/events/1/images/a photo.jpg")
	want(t, "expiry in seconds", got.Query().Get("X-Amz-Expires"), "3600")
	// An <img> sends no headers of its own, so the link mustn't need any.
	want(t, "signed headers", got.Query().Get("X-Amz-SignedHeaders"), "host")
	if got.Query().Get("X-Amz-Signature") == "" {
		t.Error("the link isn't signed")
	}
	if strings.Contains(*link, "secret") {
		t.Error("the link holds the secret key")
	}

	if link, err := ReadURL(context.Background(), newS3(), nil); link != nil || err != nil {
		t.Errorf("a link to no file = %v, %v", link, err)
	}
}

func TestUploadURL(t *testing.T) {
	link, err := newS3().UploadURL(context.Background(), "clubs/2/thumbnails/new.png", "image/png", 5242880)
	if err != nil {
		t.Fatal(err)
	}
	got := parse(t, link)
	want(t, "host", got.Host, "test-images.s3.us-east-1.amazonaws.com")
	want(t, "path", got.Path, "/clubs/2/thumbnails/new.png")
	want(t, "expiry in seconds", got.Query().Get("X-Amz-Expires"), "60")
	// The browser has to send every header that's signed. It fills in the length itself. A
	// checksum would have to be the file's own, which nobody knows here.
	want(t, "signed headers", got.Query().Get("X-Amz-SignedHeaders"), "content-length;content-type;host")
	names := slices.Sorted(maps.Keys(got.Query()))
	want(t, "parameters", strings.Join(names, " "),
		"X-Amz-Algorithm X-Amz-Credential X-Amz-Date X-Amz-Expires X-Amz-Signature X-Amz-SignedHeaders x-id")
}

// The signature is what makes S3 refuse another size, type, method, file or time. Checking it
// takes the steps that S3's documentation gives for a link: "Authenticating Requests:
// Using Query Parameters (AWS Signature Version 4)".
func TestUploadURLSignature(t *testing.T) {
	link, err := newS3().UploadURL(context.Background(), "clubs/2/thumbnails/new.png", "image/png", 5242880)
	if err != nil {
		t.Fatal(err)
	}
	got := parse(t, link)
	query := got.Query()
	signature := query.Get("X-Amz-Signature")
	query.Del("X-Amz-Signature")
	request := strings.Join([]string{
		"PUT", got.Path, strings.ReplaceAll(query.Encode(), "+", "%20"),
		"content-length:5242880", "content-type:image/png", "host:" + got.Host, "",
		"content-length;content-type;host", "UNSIGNED-PAYLOAD",
	}, "\n")
	date := query.Get("X-Amz-Date")
	scope := date[:8] + "/us-east-1/s3/aws4_request"
	text := fmt.Sprintf("AWS4-HMAC-SHA256\n%s\n%s\n%x", date, scope, sha256.Sum256([]byte(request)))
	key := []byte("AWS4secret")
	for _, part := range []string{date[:8], "us-east-1", "s3", "aws4_request", text} {
		mac := hmac.New(sha256.New, key)
		mac.Write([]byte(part))
		key = mac.Sum(nil)
	}
	want(t, "signature", signature, hex.EncodeToString(key))
}

func TestExists(t *testing.T) {
	// A stand-in for S3, on this machine.
	statuses := map[string]int{"/test-images/there.png": 200, "/test-images/missing.png": 404, "/test-images/secret.png": 403}
	s3 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodHead {
			t.Errorf("S3 was asked to %s %s, want HEAD", r.Method, r.URL.Path)
		}
		w.WriteHeader(statuses[r.URL.Path])
	}))
	defer s3.Close()
	files := NewS3(aws.Config{
		Region: "us-east-1", Credentials: credentials.NewStaticCredentialsProvider("AKIDEXAMPLE", "secret", ""), BaseEndpoint: &s3.URL,
	}, "test-images")

	for key, want := range map[string]bool{"there.png": true, "missing.png": false} {
		if got, err := files.Exists(context.Background(), key); got != want || err != nil {
			t.Errorf("%s exists = %v, %v, want %v", key, got, err, want)
		}
	}
	// Not being allowed to look isn't an answer.
	if got, err := files.Exists(context.Background(), "secret.png"); got || err == nil || !strings.Contains(err.Error(), "403") {
		t.Errorf("a forbidden file exists = %v, %v, want an error that says 403", got, err)
	}
}

func TestOpenS3NeedsARegionAndCredentials(t *testing.T) {
	for _, name := range []string{"AWS_REGION", "AWS_DEFAULT_REGION", "AWS_PROFILE", "AWS_ACCESS_KEY_ID", "AWS_SECRET_ACCESS_KEY", "AWS_SESSION_TOKEN",
		"AWS_WEB_IDENTITY_TOKEN_FILE", "AWS_CONTAINER_CREDENTIALS_RELATIVE_URI", "AWS_CONTAINER_CREDENTIALS_FULL_URI"} {
		t.Setenv(name, "")
	}
	// Nowhere else to look, so the test finds the same on every machine.
	t.Setenv("AWS_CONFIG_FILE", "/dev/null")
	t.Setenv("AWS_SHARED_CREDENTIALS_FILE", "/dev/null")
	t.Setenv("AWS_EC2_METADATA_DISABLED", "true")

	if _, err := OpenS3(context.Background(), "test-images"); err == nil || !strings.Contains(err.Error(), "AWS_REGION") {
		t.Errorf("without a region: %v", err)
	}
	t.Setenv("AWS_REGION", "us-east-1")
	if _, err := OpenS3(context.Background(), "test-images"); err == nil || !strings.Contains(err.Error(), "no AWS credentials") {
		t.Errorf("without credentials: %v", err)
	}
	t.Setenv("AWS_ACCESS_KEY_ID", "AKIDEXAMPLE")
	t.Setenv("AWS_SECRET_ACCESS_KEY", "secret")
	if _, err := OpenS3(context.Background(), "test-images"); err != nil {
		t.Errorf("with both: %v", err)
	}
}
