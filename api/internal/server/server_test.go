package server

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/GWC-Hunter-College/Event-Management-System/api/internal/web"
)

// logged collects log lines from several goroutines.
type logged struct {
	sync.Mutex
	bytes.Buffer
}

func (l *logged) Write(p []byte) (int, error) {
	l.Lock()
	defer l.Unlock()
	return l.Buffer.Write(p)
}

func (l *logged) String() string {
	l.Lock()
	defer l.Unlock()
	return l.Buffer.String()
}

func start(t *testing.T, build func(Deps) http.Handler, origins ...string) (url string, log *logged) {
	t.Helper()
	log = &logged{}
	server := httptest.NewServer(build(Deps{AllowedOrigins: origins, Log: slog.New(slog.NewTextHandler(log, nil))}))
	t.Cleanup(server.Close)
	return server.URL, log
}

func send(t *testing.T, method, url string, header map[string]string) (*http.Response, string) {
	t.Helper()
	request, err := http.NewRequest(method, url, nil)
	if err != nil {
		t.Fatal(err)
	}
	for name, value := range header {
		request.Header.Set(name, value)
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	body, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatal(err)
	}
	return response, strings.TrimSpace(string(body))
}

func want(t *testing.T, response *http.Response, body string, status int, wantBody string) {
	t.Helper()
	if response.StatusCode != status || body != wantBody {
		t.Errorf("%s %s = %d %s, want %d %s", response.Request.Method, response.Request.URL.Path, response.StatusCode, body, status, wantBody)
	}
	if got := response.Header.Get("Content-Type"); got != "application/json" {
		t.Errorf("Content-Type = %q", got)
	}
}

func TestHealth(t *testing.T) {
	url, _ := start(t, New, "*")
	response, body := send(t, "GET", url+"/health", nil)
	want(t, response, body, 200, `{"greeting":"Server running"}`)
}

func TestUnknownRoutes(t *testing.T) {
	url, _ := start(t, New, "*")
	response, body := send(t, "GET", url+"/nothing", nil)
	want(t, response, body, 404, `{"error":"There's nothing at /nothing"}`)
	response, body = send(t, "POST", url+"/health", nil)
	want(t, response, body, 405, `{"error":"/health doesn't take POST"}`)
	if got := response.Header.Get("Allow"); got != "GET, HEAD" {
		t.Errorf("Allow = %q", got)
	}
	response, body = send(t, "GET", url+"//health", nil) // redirected to the tidy path
	want(t, response, body, 200, `{"greeting":"Server running"}`)
}

// A panic, and any error, must still reach a page as JSON it's allowed to read.
func TestFailures(t *testing.T) {
	url, log := start(t, func(deps Deps) http.Handler {
		mux := http.NewServeMux()
		mux.HandleFunc("GET /panic", func(http.ResponseWriter, *http.Request) { panic("a secret detail") })
		mux.Handle("GET /refused", web.Handle(deps.Log, func(http.ResponseWriter, *http.Request) error { return web.Conflict("Already there") }))
		return wrap(deps, mux)
	}, "*")
	for path, expect := range map[string]struct {
		status int
		body   string
	}{
		"/panic":   {500, `{"error":"Internal server error"}`},
		"/refused": {409, `{"error":"Already there"}`},
	} {
		response, body := send(t, "GET", url+path, nil)
		want(t, response, body, expect.status, expect.body)
		if response.Header.Get("Access-Control-Allow-Origin") != "*" {
			t.Errorf("%s has no CORS header", path)
		}
	}
	for _, want := range []string{"a secret detail", "server_test.go", "path=/panic status=500"} {
		if !strings.Contains(log.String(), want) {
			t.Errorf("the log has no %q:\n%s", want, log)
		}
	}
}

func TestLog(t *testing.T) {
	url, log := start(t, New, "*")
	send(t, "GET", url+"/health?query=private", map[string]string{"Authorization": "Bearer secret-token"})
	send(t, "GET", url+"/nothing", nil)
	for _, want := range []string{"method=GET path=/health status=200", "method=GET path=/nothing status=404"} {
		if !strings.Contains(log.String(), want) {
			t.Errorf("the log has no %q:\n%s", want, log)
		}
	}
	for _, secret := range []string{"secret-token", "private"} {
		if strings.Contains(log.String(), secret) {
			t.Errorf("the log has %q:\n%s", secret, log)
		}
	}
}

func TestCORS(t *testing.T) {
	const site, stranger = "https://clubs.example.org", "https://stranger.example.com"
	preflight := func(origin string) map[string]string {
		return map[string]string{"Origin": origin, "Access-Control-Request-Method": "PATCH", "Access-Control-Request-Headers": "authorization,content-type"}
	}
	for name, test := range map[string]struct {
		allowed        []string
		origin, answer string
	}{
		"every site":        {[]string{"*"}, stranger, "*"},
		"a listed site":     {[]string{"https://other.example.org", site}, site, site},
		"an unlisted site":  {[]string{site}, stranger, ""},
		"no list and no * ": {nil, "", ""},
	} {
		t.Run(name, func(t *testing.T) {
			url, _ := start(t, New, test.allowed...)
			for _, method := range []string{"GET", "OPTIONS"} {
				headers := map[string]string{"Origin": test.origin}
				if method == "OPTIONS" {
					headers = preflight(test.origin)
				}
				response, _ := send(t, method, url+"/health", headers)
				if got := response.Header.Get("Access-Control-Allow-Origin"); got != test.answer {
					t.Errorf("%s: Access-Control-Allow-Origin = %q, want %q", method, got, test.answer)
				}
				if vary := response.Header.Get("Vary"); (vary == "Origin") == (test.answer == "*") {
					t.Errorf("%s: Vary = %q", method, vary)
				}
			}
		})
	}
	// The browser sends a preflight before any request with a token, to a path that may
	// not take OPTIONS itself.
	url, _ := start(t, New, "*")
	response, body := send(t, "OPTIONS", url+"/me", preflight(site))
	if response.StatusCode != 204 || body != "" {
		t.Errorf("preflight = %d %s, want an empty 204", response.StatusCode, body)
	}
	for name, want := range map[string]string{
		"Access-Control-Allow-Methods": "GET, POST, PATCH, DELETE, OPTIONS",
		"Access-Control-Allow-Headers": "Authorization, Content-Type",
	} {
		if got := response.Header.Get(name); got != want {
			t.Errorf("%s = %q, want %q", name, got, want)
		}
	}
}

// Stopping the server mustn't cut off a request that it has already started on.
func TestServeFinishesRequestsBeforeStopping(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	started, finish := make(chan struct{}), make(chan struct{})
	slow := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		close(started)
		<-finish
		_, _ = io.WriteString(w, "finished")
	})
	ctx, stop := context.WithCancel(context.Background())
	stopped := make(chan error, 1)
	go func() { stopped <- Serve(ctx, listener, slow, slog.New(slog.NewTextHandler(io.Discard, nil))) }()

	url := "http://" + listener.Addr().String()
	answer := make(chan string, 1)
	go func() {
		response, err := http.Get(url)
		if err != nil {
			answer <- err.Error()
			return
		}
		defer response.Body.Close()
		body, _ := io.ReadAll(response.Body)
		answer <- string(body)
	}()
	<-started
	stop()
	// It takes no new connections once it's stopping, but the old request is still going.
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(5 * time.Millisecond) {
		conn, err := net.Dial("tcp", listener.Addr().String())
		if err != nil {
			break
		}
		conn.Close()
		if time.Now().After(deadline) {
			t.Fatal("the server still takes connections")
		}
	}
	select {
	case err := <-stopped:
		t.Fatalf("Serve returned %v before the request finished", err)
	default:
	}
	close(finish)
	if got := <-answer; got != "finished" {
		t.Errorf("the request in progress got %q", got)
	}
	if err := <-stopped; err != nil {
		t.Errorf("Serve = %v, want nil after a clean stop", err)
	}
}

func TestServeReportsAListenerThatFails(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	listener.Close()
	if err := Serve(context.Background(), listener, nil, slog.New(slog.NewTextHandler(io.Discard, nil))); err == nil {
		t.Error("Serve = nil, want an error")
	}
}
