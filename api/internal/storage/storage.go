// Package storage is where image files live. Their bytes never pass through the API: it
// only hands out links that let a browser upload a file, or show one, itself.
package storage

import "context"

// Files is a private store of files, each under a key such as
// clubs/2/thumbnails/a0000000-0000-0000-0000-000000000001.png.
type Files interface {
	// ReadURL returns a link that anyone can open the file with, for about an hour.
	ReadURL(ctx context.Context, key string) (string, error)
	// UploadURL returns a link that anyone can PUT the file to, for a minute. The request's
	// Content-Type has to be mimetype, and the file exactly size bytes long.
	UploadURL(ctx context.Context, key, mimetype string, size int64) (string, error)
	// Exists says whether the file has been uploaded.
	Exists(ctx context.Context, key string) (bool, error)
}

// ReadURL is files.ReadURL for a file that may not exist: no key gives no link.
func ReadURL(ctx context.Context, files Files, key *string) (*string, error) {
	if key == nil {
		return nil, nil
	}
	url, err := files.ReadURL(ctx, *key)
	return &url, err
}
