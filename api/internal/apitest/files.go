package apitest

import "context"

// Files stands in for S3. Its links are easy to predict.
type Files struct{}

func (Files) ReadURL(_ context.Context, key string) (string, error) {
	return "https://images.test/" + key, nil
}
