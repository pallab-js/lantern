// Package intercept parks matching exchanges in a queue awaiting
// Forward/Drop/Edit, for both requests and responses.
package intercept

import (
	"sync"
	"time"
)

// Stage identifies whether a request or response is being intercepted.
type Stage int

const (
	Request Stage = iota
	Response
)

// Action is the decision applied to a parked exchange.
type Action int

const (
	Forward Action = iota
	Drop
)

// Meta is the lightweight description shown in the queue UI.
type Meta struct {
	Method string `json:"method"`
	Host   string `json:"host"`
	Path   string `json:"path"`
	Code   int    `json:"code"`
}

// Item is a parked exchange awaiting a decision.
type Item struct {
	ID    int64  `json:"id"`
	Stage Stage  `json:"stage"`
	Meta  Meta   `json:"meta"`
	Raw   []byte `json:"raw"`

	decision chan decision
}

type decision struct {
	action Action
	raw    []byte
}

// View is the serializable projection of an Item for the UI.
type View struct {
	ID    int64  `json:"id"`
	Stage Stage  `json:"stage"`
	Meta  Meta   `json:"meta"`
	Raw   []byte `json:"raw"`
}

// Queue holds parked items and resolves them.
type Queue struct {
	mu       sync.Mutex
	items    map[int64]*Item
	order    []int64
	nextID   int64
	reqOn    bool
	respOn   bool
	onChange func(View, bool) // view, resolved?
}

// New creates an empty queue.
func New() *Queue {
	return &Queue{items: make(map[int64]*Item)}
}

// SetChangeHandler registers a callback fired on enqueue (resolved=false) and
// resolve (resolved=true).
func (q *Queue) SetChangeHandler(fn func(View, bool)) {
	q.mu.Lock()
	q.onChange = fn
	q.mu.Unlock()
}

// SetEnabled toggles request/response interception.
func (q *Queue) SetEnabled(req, resp bool) {
	q.mu.Lock()
	q.reqOn, q.respOn = req, resp
	q.mu.Unlock()
}

// Enabled reports whether the given stage is intercepted.
func (q *Queue) Enabled(stage Stage) bool {
	q.mu.Lock()
	defer q.mu.Unlock()
	if stage == Request {
		return q.reqOn
	}
	return q.respOn
}

// Enqueue parks an item and returns it. The caller blocks on Wait.
func (q *Queue) Enqueue(stage Stage, meta Meta, raw []byte) *Item {
	q.mu.Lock()
	q.nextID++
	it := &Item{ID: q.nextID, Stage: stage, Meta: meta, Raw: raw, decision: make(chan decision, 1)}
	q.items[it.ID] = it
	q.order = append(q.order, it.ID)
	cb := q.onChange
	q.mu.Unlock()
	if cb != nil {
		cb(it.view(), false)
	}
	return it
}

// Wait blocks until the item is resolved or the timeout elapses. The bool is
// false on timeout (treated as Forward by the caller).
func (q *Queue) Wait(it *Item, timeout time.Duration) (Action, []byte, bool) {
	select {
	case d := <-it.decision:
		return d.action, d.raw, true
	case <-time.After(timeout):
		return Forward, nil, false
	}
}

// Resolve applies a decision to an item by id.
func (q *Queue) Resolve(id int64, action Action, raw []byte) bool {
	q.mu.Lock()
	it, ok := q.items[id]
	if !ok {
		q.mu.Unlock()
		return false
	}
	delete(q.items, id)
	cb := q.onChange
	q.mu.Unlock()
	select {
	case it.decision <- decision{action: action, raw: raw}:
	default:
	}
	if cb != nil {
		cb(it.view(), true)
	}
	return true
}

// List returns the current queue contents (oldest first).
func (q *Queue) List() []View {
	q.mu.Lock()
	defer q.mu.Unlock()
	out := make([]View, 0, len(q.order))
	for _, id := range q.order {
		if it, ok := q.items[id]; ok {
			out = append(out, it.view())
		}
	}
	return out
}

// ForwardAll resolves every queued item as Forward.
func (q *Queue) ForwardAll() {
	q.mu.Lock()
	ids := append([]int64(nil), q.order...)
	q.mu.Unlock()
	for _, id := range ids {
		q.Resolve(id, Forward, nil)
	}
}

func (it *Item) view() View {
	return View{ID: it.ID, Stage: it.Stage, Meta: it.Meta, Raw: it.Raw}
}