package runner

import (
	"bytes"
	"fmt"
	"sync"
)

const (
	// maxLine bounds how much of an unterminated line is held in memory. A
	// longer line is delivered in pieces rather than stalling the task.
	maxLine = 1 << 20
	// maxCapture bounds the output kept per task; the oldest is dropped.
	maxCapture = 16 << 20
)

// lineWriter splits a byte stream into lines. It always accepts everything
// written to it, so a task can never block on its own output.
type lineWriter struct {
	max  int
	emit func(line string)
	buf  []byte
}

func (w *lineWriter) Write(p []byte) (int, error) {
	n := len(p)
	for len(p) > 0 {
		end := bytes.IndexByte(p, '\n')
		chunk := p
		if end >= 0 {
			chunk = p[:end]
		}
		if room := w.max - len(w.buf); len(chunk) > room {
			w.buf = append(w.buf, chunk[:room]...)
			w.flush()
			p = p[room:]
			continue
		}
		w.buf = append(w.buf, chunk...)
		if end < 0 {
			break
		}
		w.buf = bytes.TrimSuffix(w.buf, []byte("\r"))
		w.flush()
		p = p[end+1:]
	}
	return n, nil
}

// Close delivers a final line that had no newline.
func (w *lineWriter) Close() {
	if len(w.buf) > 0 {
		w.flush()
	}
}

func (w *lineWriter) flush() {
	w.emit(string(w.buf))
	w.buf = w.buf[:0]
}

// tailBuffer keeps the most recent lines of a task's output.
type tailBuffer struct {
	mu      sync.Mutex
	max     int
	buf     []byte
	dropped int
}

func (b *tailBuffer) addLine(line string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.buf = append(append(b.buf, line...), '\n')
	// Trim only once the buffer has doubled, so each byte is moved rarely.
	if len(b.buf) > 2*b.max {
		b.trim()
	}
}

func (b *tailBuffer) trim() {
	cut := len(b.buf) - b.max
	if cut <= 0 {
		return
	}
	if nl := bytes.IndexByte(b.buf[cut:], '\n'); nl >= 0 && cut+nl+1 < len(b.buf) {
		cut += nl + 1
	}
	b.dropped += cut
	b.buf = append(b.buf[:0], b.buf[cut:]...)
}

func (b *tailBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.trim()
	if b.dropped > 0 {
		return fmt.Sprintf("[orbit: %d bytes omitted]\n%s", b.dropped, b.buf)
	}
	return string(b.buf)
}
