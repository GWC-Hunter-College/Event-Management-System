package storage

import (
	"context"
	"net/url"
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
