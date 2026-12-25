package apitest

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"sync"
)

// Files stands in for S3. Its links are easy to predict.
type Files struct {
	mu       sync.Mutex
	uploaded map[string]bool
	stopped  bool
}

func (*Files) ReadURL(_ context.Context, key string) (string, error) {
	return "https://images.test/" + key, nil
}

func (*Files) UploadURL(_ context.Context, key, mimetype string, size int64) (string, error) {
	return fmt.Sprintf("https://images.test/%s?upload=%s&size=%d", key, url.QueryEscape(mimetype), size), nil
}

func (f *Files) Exists(_ context.Context, key string) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.stopped {
		return false, errors.New("S3 doesn't answer")
	}
	return f.uploaded[key], nil
}

// Stop makes S3 stop answering. Links can still be signed, because that takes no call.
func (f *Files) Stop() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.stopped = true
}

// Put uploads a file, as a browser does with an upload link.
func (f *Files) Put(key string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.uploaded == nil {
		f.uploaded = map[string]bool{}
	}
	f.uploaded[key] = true
}
