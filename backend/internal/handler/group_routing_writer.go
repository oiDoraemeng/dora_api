package handler

import (
	"bufio"
	"bytes"
	"errors"
	"net"
	"net/http"
	"sync"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
)

type groupRoutingWriter struct {
	mu                   sync.Mutex
	parent               gin.ResponseWriter
	header               http.Header
	status, size         int
	body, frame          bytes.Buffer
	attempt              *service.GroupRoutingAttempt
	committed, keepalive bool
	streamFailure        string
	onContent            func()
}

func newGroupRoutingWriter(w gin.ResponseWriter, a *service.GroupRoutingAttempt) *groupRoutingWriter {
	return &groupRoutingWriter{parent: w, header: w.Header().Clone(), status: 200, size: -1, attempt: a}
}
func (w *groupRoutingWriter) Header() http.Header { return w.header }
func (w *groupRoutingWriter) WriteHeader(code int) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.size < 0 {
		w.status = code
	}
}
func (w *groupRoutingWriter) WriteHeaderNow() {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.size < 0 {
		w.size = 0
	}
}
func (w *groupRoutingWriter) Status() int                       { w.mu.Lock(); defer w.mu.Unlock(); return w.status }
func (w *groupRoutingWriter) Size() int                         { w.mu.Lock(); defer w.mu.Unlock(); return w.size }
func (w *groupRoutingWriter) Written() bool                     { return w.Size() >= 0 }
func (w *groupRoutingWriter) WriteString(s string) (int, error) { return w.Write([]byte(s)) }
func (w *groupRoutingWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.size < 0 {
		w.size = 0
	}
	w.size += len(p)
	if w.committed {
		w.observeFailure(p)
		return w.parent.Write(p)
	}
	limit := 128 << 20
	if w.attempt.Request.Stream {
		limit = 1 << 20
	}
	if w.body.Len()+len(p) > limit {
		w.attempt.Cancel(errors.New("pre_content_buffer_limit"))
		return 0, errors.New("routing response buffer limit")
	}
	w.body.Write(p)
	if w.attempt.Request.Stream {
		w.frame.Write(p)
		for {
			b := w.frame.Bytes()
			end := bytes.Index(b, []byte("\n\n"))
			separator := 2
			if end < 0 {
				end = bytes.Index(b, []byte("\r\n\r\n"))
				separator = 4
			}
			if end < 0 {
				break
			}
			frame := append([]byte(nil), w.frame.Next(end+separator)...)
			w.observeFailure(frame)
			if w.status < 400 && service.GroupRoutingContentEvent(frame) {
				if !w.attempt.MarkContent() {
					return 0, errors.New("group attempt expired")
				}
				if w.onContent != nil {
					w.onContent()
				}
				w.observeFailure(w.frame.Bytes())
				return len(p), w.commitLocked()
			}
		}
	}
	return len(p), nil
}

func (w *groupRoutingWriter) observeFailure(p []byte) {
	for _, line := range bytes.Split(p, []byte("\n")) {
		line = bytes.TrimSpace(line)
		if !bytes.HasPrefix(line, []byte("data:")) {
			continue
		}
		data := bytes.TrimSpace(line[5:])
		kind := gjson.GetBytes(data, "type").String()
		if kind == "error" || kind == "response.failed" || gjson.GetBytes(data, "error").Exists() || service.GroupRoutingSafetyRefusal(data) {
			w.streamFailure = string(data)
		}
	}
}
func (w *groupRoutingWriter) FailureBody() []byte {
	w.mu.Lock()
	defer w.mu.Unlock()
	return []byte(w.streamFailure)
}
func (w *groupRoutingWriter) commitLocked() error {
	if w.committed {
		return nil
	}
	w.committed = true
	for k, v := range w.header {
		w.parent.Header()[k] = append([]string(nil), v...)
	}
	w.parent.WriteHeader(w.status)
	_, err := w.parent.Write(w.body.Bytes())
	w.body.Reset()
	w.frame.Reset()
	return err
}
func (w *groupRoutingWriter) Commit() { w.mu.Lock(); defer w.mu.Unlock(); _ = w.commitLocked() }
func (w *groupRoutingWriter) Flush() {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.committed {
		w.parent.Flush()
	}
}
func (w *groupRoutingWriter) Keepalive() {
	w.mu.Lock()
	defer w.mu.Unlock()
	if !w.committed {
		w.keepalive = true
		w.parent.Header().Set("Content-Type", "text/event-stream")
		w.parent.Header().Set("Cache-Control", "no-cache")
		w.parent.Header().Set("X-Accel-Buffering", "no")
		_, _ = w.parent.Write([]byte(": keepalive\n\n"))
		w.parent.Flush()
	}
}
func (w *groupRoutingWriter) Body() []byte {
	w.mu.Lock()
	defer w.mu.Unlock()
	return append([]byte(nil), w.body.Bytes()...)
}
func (w *groupRoutingWriter) CloseNotify() <-chan bool { return w.parent.CloseNotify() }
func (w *groupRoutingWriter) Pusher() http.Pusher      { return nil }
func (w *groupRoutingWriter) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	return nil, nil, errors.New("smart routing does not support hijacking")
}

var _ gin.ResponseWriter = (*groupRoutingWriter)(nil)
