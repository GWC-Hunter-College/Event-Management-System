// Package storage is where image files live. Their bytes never pass through the API: it
// only hands out links that let a browser fetch a file itself.
package storage

import "context"

// Files is a private store of files, each under a key such as
// clubs/2/thumbnails/a0000000-0000-0000-0000-000000000001.png.
type Files interface {
	// ReadURL returns a link that anyone can open the file with, for about an hour.
	ReadURL(ctx context.Context, key string) (string, error)
}

// ReadURL is files.ReadURL for a file that may not exist: no key gives no link.
func ReadURL(ctx context.Context, files Files, key *string) (*string, error) {
	if key == nil {
		return nil, nil
	}
	url, err := files.ReadURL(ctx, *key)
	return &url, err
}
