package download

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestDownload(t *testing.T) {
	body := strings.Repeat("barista", 1000)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", strconv.Itoa(len(body)))
		_, _ = w.Write([]byte(body))
	}))
	defer srv.Close()
	dest := filepath.Join(t.TempDir(), "jdk.bin")
	var lastReceived, lastTotal int64
	err := Download(context.Background(), srv.URL, dest, &Options{
		Backoff: time.Millisecond,
		OnProgress: func(received, total int64) {
			lastReceived, lastTotal = received, total
		},
	})
	if err != nil {
		t.Fatalf("Download: %v", err)
	}
	data, err := os.ReadFile(dest)
	if err != nil || string(data) != body {
		t.Fatalf("content mismatch: %v", err)
	}
	if lastReceived != int64(len(body)) || lastTotal != int64(len(body)) {
		t.Errorf("progress = %d/%d, want %d/%d", lastReceived, lastTotal, len(body), len(body))
	}
}

func TestDownloadHTTPError(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	defer srv.Close()
	dest := filepath.Join(t.TempDir(), "jdk.bin")
	retries := 0
	err := Download(context.Background(), srv.URL, dest, &Options{
		Backoff: time.Millisecond,
		OnRetry: func(int, error) { retries++ },
	})
	if err == nil {
		t.Fatal("want error for 404")
	}
	if retries != 0 {
		t.Errorf("404 must not retry, got %d retries", retries)
	}
}

func TestDownloadRetryResume(t *testing.T) {
	full := strings.Repeat("barista-jdk-archive", 1000)
	var calls int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if calls == 1 {
			w.Header().Set("Content-Length", strconv.Itoa(len(full)))
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(full[:len(full)/2]))
			return
		}
		if !strings.HasPrefix(r.Header.Get("Range"), "bytes=") {
			t.Error("second request should carry a Range header")
		}
		var from int
		_, _ = fmt.Sscanf(r.Header.Get("Range"), "bytes=%d-", &from)
		w.Header().Set("Content-Length", strconv.Itoa(len(full)-from))
		w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", from, len(full)-1, len(full)))
		w.WriteHeader(http.StatusPartialContent)
		_, _ = w.Write([]byte(full[from:]))
	}))
	defer srv.Close()
	dest := filepath.Join(t.TempDir(), "jdk.bin")
	var retries int
	err := Download(context.Background(), srv.URL, dest, &Options{
		Backoff: time.Millisecond,
		OnRetry: func(int, error) { retries++ },
	})
	if err != nil {
		t.Fatalf("Download with resume: %v", err)
	}
	if retries != 1 || calls != 2 {
		t.Errorf("retries = %d, calls = %d; want 1 and 2", retries, calls)
	}
	data, err := os.ReadFile(dest)
	if err != nil || string(data) != full {
		t.Errorf("resumed content mismatch (len %d, want %d)", len(data), len(full))
	}
}

func TestDownloadRetryExhausted(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()
	dest := filepath.Join(t.TempDir(), "jdk.bin")
	retries := 0
	err := Download(context.Background(), srv.URL, dest, &Options{
		Attempts: 3,
		Backoff:  time.Millisecond,
		OnRetry:  func(int, error) { retries++ },
	})
	if err == nil {
		t.Fatal("want error after exhausting attempts")
	}
	if retries != 2 {
		t.Errorf("retries = %d, want 2 (attempts-1)", retries)
	}
}

func TestRangeValidation(t *testing.T) {
	for _, tc := range []struct {
		header string
		length int64
		valid  bool
	}{
		{"bytes 3-5/9", 3, true}, {"bytes 3-8/9", -1, true}, {"bytes 3-9/9", 7, false}, {"bytes 0-5/9", 6, false}, {"bytes 3-5/9", 2, false}, {"bytes 3-2/9", 0, false}, {"bytes 3-5/*", 3, false}, {"", 3, false},
	} {
		if _, _, err := parseRange(tc.header, 3, tc.length); (err == nil) != tc.valid {
			t.Errorf("%+v: %v", tc, err)
		}
	}
}

func TestResumeShortSegment(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Range", "bytes 3-5/9")
		w.WriteHeader(http.StatusPartialContent)
		_, _ = w.Write([]byte("def"))
	}))
	defer srv.Close()
	p := filepath.Join(t.TempDir(), "partial")
	if err := os.WriteFile(p, []byte("abc"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := Download(t.Context(), srv.URL, p, &Options{Attempts: 1}); err == nil {
		t.Fatal("accepted 6/9 bytes")
	}
}

func TestResumeChangedEntity(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		switch calls {
		case 1:
			w.Header().Set("ETag", "\"old\"")
			w.Header().Set("Content-Length", "6")
			_, _ = w.Write([]byte("abc"))
		case 2:
			if r.Header.Get("If-Range") != "\"old\"" {
				t.Error("missing If-Range")
			}
			w.Header().Set("ETag", "\"new\"")
			w.Header().Set("Content-Range", "bytes 3-5/6")
			w.WriteHeader(http.StatusPartialContent)
			_, _ = w.Write([]byte("def"))
		default:
			if r.Header.Get("Range") != "" {
				t.Error("expected full restart")
			}
			_, _ = w.Write([]byte("newest"))
		}
	}))
	defer srv.Close()
	p := filepath.Join(t.TempDir(), "file")
	if err := Download(t.Context(), srv.URL, p, &Options{Attempts: 3, Backoff: time.Millisecond}); err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(p); err != nil || string(data) != "newest" {
		t.Fatalf("got %q: %v", data, err)
	}
}

func TestIdleTimeout(t *testing.T) {
	for _, body := range []bool{true, false} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if body {
				_, _ = w.Write([]byte("abc"))
				w.(http.Flusher).Flush()
			}
			<-r.Context().Done()
		}))
		ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
		err := Download(ctx, srv.URL, filepath.Join(t.TempDir(), "file"), &Options{Attempts: 1, IdleTimeout: 100 * time.Millisecond})
		if err != context.DeadlineExceeded || ctx.Err() != nil {
			t.Errorf("expected idle timeout, got %v (parent %v)", err, ctx.Err())
		}
		cancel()
		srv.Close()
	}
}
