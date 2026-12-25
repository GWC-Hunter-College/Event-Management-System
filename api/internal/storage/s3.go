package storage

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/s3"
)

const readTime = time.Hour // see "Image URLs" in database/docs/schema-review.md

// S3 keeps files in one private bucket. It signs links with the server's own AWS
// credentials, which takes no call to AWS.
type S3 struct {
	bucket  string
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
	return &S3{bucket: bucket, presign: s3.NewPresignClient(s3.NewFromConfig(config))}
}

func (s *S3) ReadURL(ctx context.Context, key string) (string, error) {
	request, err := s.presign.PresignGetObject(ctx, &s3.GetObjectInput{Bucket: &s.bucket, Key: &key}, s3.WithPresignExpires(readTime))
	if err != nil {
		return "", fmt.Errorf("sign a link to %s: %w", key, err)
	}
	return request.URL, nil
}
