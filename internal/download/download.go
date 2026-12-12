package download

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"
)

type progressWriter struct {
	w        io.Writer
	received int64
	total    int64
	on       func(received, total int64)
}

func (pw *progressWriter) Write(p []byte) (int, error) {
	n, err := pw.w.Write(p)
	pw.received += int64(n)
	if pw.on != nil {
		pw.on(pw.received, pw.total)
	}
	return n, err
}

const DefaultAttempts = 10

type Options struct {
	Attempts    int
	IdleTimeout time.Duration
	Backoff     time.Duration
	OnProgress  func(received, total int64)
	OnRetry     func(attempt int, err error)
	OnFallback  func(fallbackURL string, err error)
}

type permanentError struct{ msg string }

func (e *permanentError) Error() string { return e.msg }

func Download(ctx context.Context, url, dest string, opts *Options) error {
	o := Options{Attempts: DefaultAttempts, IdleTimeout: time.Minute, Backoff: 2 * time.Second}
	if opts != nil {
		if opts.IdleTimeout > 0 {
			o.IdleTimeout = opts.IdleTimeout
		}
		if opts.Attempts > 0 {
			o.Attempts = opts.Attempts
		}
		if opts.Backoff > 0 {
			o.Backoff = opts.Backoff
		}
		o.OnProgress = opts.OnProgress
		o.OnRetry = opts.OnRetry
	}
	var err error
	var state resumeState
	delay := min(o.Backoff, 30*time.Second)
	for attempt := 1; attempt <= o.Attempts; attempt++ {
		err = state.downloadOnce(ctx, url, dest, o)
		if err == nil {
			return nil
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		var perm *permanentError
		if errors.As(err, &perm) {
			return err
		}
		if attempt == o.Attempts {
			break
		}
		if o.OnRetry != nil {
			o.OnRetry(attempt+1, err)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(delay):
			delay = min(2*delay, 30*time.Second)
		}
	}
	return err
}

type resumeState struct {
	validator string
	total     int64
	restart   bool
}

func validator(h http.Header) string {
	if tag := h.Get("ETag"); strings.HasPrefix(tag, "\"") {
		return tag
	}
	return h.Get("Last-Modified")
}

func parseRange(header string, offset, length int64) (int64, int64, error) {
	var start, end, total int64
	if n, err := fmt.Sscanf(header, "bytes %d-%d/%d", &start, &end, &total); err != nil || n != 3 ||
		header != fmt.Sprintf("bytes %d-%d/%d", start, end, total) || start != offset || end < start || end >= total ||
		(length >= 0 && length != end-start+1) {
		return 0, 0, fmt.Errorf("invalid Content-Range %q at offset %d", header, offset)
	}
	return end + 1, total, nil
}

func (s *resumeState) downloadOnce(parent context.Context, url, dest string, o Options) (result error) {
	ctx, cancel := context.WithCancelCause(parent)
	timer := time.AfterFunc(o.IdleTimeout, func() { cancel(context.DeadlineExceeded) })
	defer func() {
		timer.Stop()
		if result != nil && ctx.Err() != nil {
			result = context.Cause(ctx)
		}
		cancel(nil)
	}()
	var resumed int64
	if fi, err := os.Stat(dest); err == nil && !s.restart {
		resumed = fi.Size()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept-Encoding", "identity")
	if resumed > 0 {
		req.Header.Set("Range", "bytes="+strconv.FormatInt(resumed, 10)+"-")
		if s.validator != "" {
			req.Header.Set("If-Range", s.validator)
		}
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	timer.Reset(o.IdleTimeout)
	var f *os.File
	end, total := resp.ContentLength, resp.ContentLength
	switch {
	case resp.StatusCode == http.StatusOK:
		resumed = 0
		f, err = os.Create(dest)
		if err == nil {
			*s = resumeState{validator: validator(resp.Header), total: total}
		}
	case resp.StatusCode == http.StatusPartialContent && resumed > 0:
		end, total, err = parseRange(resp.Header.Get("Content-Range"), resumed, resp.ContentLength)
		if err != nil {
			s.restart = true
			return err
		}
		tag := validator(resp.Header)
		if (s.total > 0 && s.total != total) || (s.validator != "" && tag != "" && s.validator != tag) {
			s.restart = true
			return errors.New("resource changed while resuming download")
		}
		if s.validator == "" {
			s.validator = tag
		}
		s.total = total
		f, err = os.OpenFile(dest, os.O_WRONLY|os.O_APPEND, 0644)
	case resp.StatusCode == http.StatusRequestedRangeNotSatisfiable && resumed > 0:
		s.restart = true
		return errors.New("server rejected the resume range, restarting from scratch")
	case resp.StatusCode >= 400 && resp.StatusCode < 500:
		return &permanentError{msg: fmt.Sprintf("unexpected HTTP %s", resp.Status)}
	default:
		return fmt.Errorf("unexpected HTTP %s", resp.Status)
	}
	if err != nil {
		return err
	}
	pw := &progressWriter{w: f, received: resumed, total: total, on: func(received, total int64) {
		timer.Reset(o.IdleTimeout)
		if o.OnProgress != nil {
			o.OnProgress(received, total)
		}
	}}
	_, copyErr := io.Copy(pw, resp.Body)
	closeErr := f.Close()
	if end >= 0 && pw.received > end {
		s.restart = true
		if err := os.Truncate(dest, resumed); err != nil {
			return err
		}
		return errors.New("response exceeds declared byte range")
	}
	if copyErr != nil {
		return copyErr
	}
	if closeErr != nil {
		return closeErr
	}
	if total >= 0 && pw.received != total {
		return fmt.Errorf("incomplete download: received %d of %d bytes: %w", pw.received, total, io.ErrUnexpectedEOF)
	}
	return nil
}
