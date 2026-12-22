package handler

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
)

// The panel receives normalized SSE while the gateway keeps ordinary billing,
// cancellation and usage accounting. Heartbeats also cover upstream thinking time.
func newProbeEventStream(c *gin.Context, ctx context.Context, cancel context.CancelFunc) (func(string, any), func()) {
	c.Header("Content-Type", "text/event-stream")
	c.Header("Cache-Control", "no-cache, no-transform")
	c.Header("X-Accel-Buffering", "no")
	var mu sync.Mutex
	write := func(frame string) {
		mu.Lock()
		defer mu.Unlock()
		if c.Request.Context().Err() != nil {
			return
		}
		if _, err := fmt.Fprint(c.Writer, frame); err != nil {
			cancel()
			return
		}
		c.Writer.Flush()
	}
	done, stopped := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(stopped)
		ticker := time.NewTicker(10 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-done:
				return
			case <-ctx.Done():
				return
			case <-ticker.C:
				write(": keepalive\n\n")
			}
		}
	}()
	var once sync.Once
	return func(event string, data any) {
		body, _ := json.Marshal(data)
		write("event: " + event + "\ndata: " + string(body) + "\n\n")
	}, func() { once.Do(func() { close(done); <-stopped }) }
}

// Native events can be split at any byte, including inside UTF-8 and SSE lines.
// Only visible answer text is forwarded; reasoning/thinking events are excluded.
type probeTextStream struct {
	pending       string
	data          []string
	secret        string
	redactionTail string
	emit          func(string)
}

func (p *probeTextStream) Write(chunk []byte) {
	p.pending += string(chunk)
	for {
		index := strings.IndexByte(p.pending, '\n')
		if index < 0 {
			return
		}
		line := strings.TrimSuffix(p.pending[:index], "\r")
		p.pending = p.pending[index+1:]
		p.line(line)
	}
}

func (p *probeTextStream) line(line string) {
	if line == "" {
		p.event()
		return
	}
	if strings.HasPrefix(line, "data:") {
		p.data = append(p.data, strings.TrimPrefix(strings.TrimPrefix(line, "data:"), " "))
	}
}

func (p *probeTextStream) event() {
	if len(p.data) == 0 {
		return
	}
	raw := strings.Join(p.data, "\n")
	p.data = nil
	var event map[string]any
	if json.Unmarshal([]byte(raw), &event) != nil || probePayloadError(event) != "" {
		return
	}
	// Completed snapshots repeat earlier deltas and are reconciled by the final result.
	if kind, _ := event["type"].(string); strings.HasSuffix(kind, ".done") || kind == "response.completed" || kind == "response.incomplete" {
		return
	}
	text, _ := probePayloadText(event)
	p.safeEmit(text, false)
}

func (p *probeTextStream) safeEmit(text string, final bool) {
	p.redactionTail += text
	if p.secret != "" {
		p.redactionTail = strings.ReplaceAll(p.redactionTail, p.secret, "[redacted]")
	}
	cut := len(p.redactionTail)
	if !final && len(p.secret) > 0 {
		cut -= len(p.secret) - 1
		if cut < 0 {
			cut = 0
		}
		for cut > 0 && cut < len(p.redactionTail) && !utf8.RuneStart(p.redactionTail[cut]) {
			cut--
		}
	}
	if cut > 0 {
		p.emit(p.redactionTail[:cut])
		p.redactionTail = p.redactionTail[cut:]
	}
}

func (p *probeTextStream) Finish() {
	if p.pending != "" {
		p.line(strings.TrimSuffix(p.pending, "\r"))
		p.pending = ""
	}
	p.event()
	p.safeEmit("", true)
}
