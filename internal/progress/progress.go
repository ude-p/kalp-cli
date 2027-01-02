package progress

import (
	"fmt"
	"io"
	"time"
)

type Tracker struct {
	w       io.Writer
	total   int
	current int
	name    string
	start   time.Time
}

func New(w io.Writer, total int) *Tracker {
	return &Tracker{w: w, total: total}
}

func (t *Tracker) Start(name string) {
	if t == nil || t.w == nil {
		return
	}
	t.current++
	t.name = name
	t.start = time.Now()
	fmt.Fprintf(t.w, "\n[%d/%d] %s\n", t.current, t.total, name)
}

func (t *Tracker) Done() {
	if t == nil || t.w == nil {
		return
	}
	fmt.Fprintf(t.w, "[%d/%d] ✓ %s (%s)\n", t.current, t.total, t.name, time.Since(t.start).Round(100*time.Millisecond))
}

func (t *Tracker) Fail() {
	if t == nil || t.w == nil {
		return
	}
	fmt.Fprintf(t.w, "[%d/%d] ✗ %s (%s)\n", t.current, t.total, t.name, time.Since(t.start).Round(100*time.Millisecond))
}

func (t *Tracker) Run(name string, fn func() error) error {
	t.Start(name)
	if err := fn(); err != nil {
		t.Fail()
		return err
	}
	t.Done()
	return nil
}
