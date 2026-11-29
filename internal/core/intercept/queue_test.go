package intercept

import (
	"testing"
	"time"
)

func TestEnqueueForwardWithEdit(t *testing.T) {
	q := New()
	it := q.Enqueue(Request, Meta{Method: "GET", Host: "h", Path: "/"}, []byte("orig"))

	type result struct {
		action Action
		raw    []byte
		ok     bool
	}
	ch := make(chan result, 1)
	go func() {
		a, raw, ok := q.Wait(it, time.Second)
		ch <- result{a, raw, ok}
	}()

	// Give Wait a moment to block, then resolve.
	time.Sleep(10 * time.Millisecond)
	if !q.Resolve(it.ID, Forward, []byte("edited")) {
		t.Fatal("resolve failed")
	}
	r := <-ch
	if !r.ok || r.action != Forward || string(r.raw) != "edited" {
		t.Fatalf("got %+v", r)
	}
}

func TestDrop(t *testing.T) {
	q := New()
	it := q.Enqueue(Request, Meta{}, []byte("x"))
	go func() { _, _, _ = q.Wait(it, time.Second) }()
	time.Sleep(10 * time.Millisecond)
	if !q.Resolve(it.ID, Drop, nil) {
		t.Fatal("drop resolve failed")
	}
	if len(q.List()) != 0 {
		t.Fatal("queue should be empty after drop")
	}
}

func TestForwardAll(t *testing.T) {
	q := New()
	a := q.Enqueue(Request, Meta{}, []byte("a"))
	b := q.Enqueue(Response, Meta{}, []byte("b"))
	go func() { _, _, _ = q.Wait(a, time.Second) }()
	go func() { _, _, _ = q.Wait(b, time.Second) }()
	time.Sleep(10 * time.Millisecond)
	q.ForwardAll()
	if len(q.List()) != 0 {
		t.Fatal("ForwardAll should drain the queue")
	}
}

func TestDisabledStageNotEnqueued(t *testing.T) {
	q := New()
	q.SetEnabled(false, false)
	if q.Enabled(Request) || q.Enabled(Response) {
		t.Fatal("stages should be disabled")
	}
}