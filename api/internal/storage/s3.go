package storage

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"
	smithyhttp "github.com/aws/smithy-go/transport/http"
)

const (
	readTime   = time.Hour        // see "Image URLs" in database/docs/schema-review.md
	uploadTime = time.Minute      // to start an upload; it can take longer to finish
	answerTime = 10 * time.Second // for S3 to answer a question
)

// S3 keeps files in one private bucket. It signs links with the server's own AWS
// credentials, which takes no call to AWS. Only Exists makes one.
type S3 struct {
	bucket  string
	client  *s3.Client
	presign *s3.PresignClient
}

// OpenS3 finds the AWS region and credentials where the AWS SDK always looks: the
// environment, a config file, or the machine's role. It checks that they're there, so a
// missing one shows up now and not in the first response with an image.
func OpenS3(ctx context.Context, bucket string) (*S3, error) {
	config, err := config.LoadDefaultConfig(ctx)
	if err != nil {
		return nil, err
	}
	if config.Region == "" {
		return nil, errors.New("AWS_REGION isn't set")
	}
	if _, err := config.Credentials.Retrieve(ctx); err != nil {
		return nil, fmt.Errorf("no AWS credentials: %w", err)
	}
	return NewS3(config, bucket), nil
}

func NewS3(config aws.Config, bucket string) *S3 {
	client := s3.NewFromConfig(config)
	return &S3{bucket: bucket, client: client, presign: s3.NewPresignClient(client)}
}

func (s *S3) ReadURL(ctx context.Context, key string) (string, error) {
	request, err := s.presign.PresignGetObject(ctx, &s3.GetObjectInput{Bucket: &s.bucket, Key: &key}, s3.WithPresignExpires(readTime))
	if err != nil {
		return "", fmt.Errorf("sign a link to %s: %w", key, err)
	}
	return request.URL, nil
}

// UploadURL signs the type and the size into the link, so S3 refuses an upload of any
// other. The SDK leaves the type out on its own, since it's given no file, so an option
// puts it back.
func (s *S3) UploadURL(ctx context.Context, key, mimetype string, size int64) (string, error) {
	withType := s3.WithAPIOptions(smithyhttp.SetHeaderValue("Content-Type", mimetype))
	request, err := s.presign.PresignPutObject(ctx, &s3.PutObjectInput{Bucket: &s.bucket, Key: &key, ContentLength: &size},
		s3.WithPresignExpires(uploadTime), s3.WithPresignClientFromClientOptions(withType))
	if err != nil {
		return "", fmt.Errorf("sign an upload to %s: %w", key, err)
	}
	return request.URL, nil
}

// Exists needs s3:ListBucket as well as s3:GetObject. Without it, S3 answers that a
// missing file is forbidden, which is an error here and not a no.
func (s *S3) Exists(ctx context.Context, key string) (bool, error) {
	ctx, cancel := context.WithTimeout(ctx, answerTime)
	defer cancel()
	_, err := s.client.HeadObject(ctx, &s3.HeadObjectInput{Bucket: &s.bucket, Key: &key})
	var missing *types.NotFound
	if errors.As(err, &missing) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("look for %s: %w", key, err)
	}
	return true, nil
}
