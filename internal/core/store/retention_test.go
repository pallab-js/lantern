package store

import (
	"fmt"
	"testing"
	"time"
)

func insertDated(t *testing.T, s *Store, createdMs int64, raw string) int64 {
	t.Helper()
	id, err := s.InsertRequest(NewRequest{
		Source: "proxy", Host: "example.com", Port: 80, Method: "GET", Path: "/",
		Raw: []byte(raw), CreatedMs: createdMs,
	})
	if err != nil {
		t.Fatalf("insert request: %v", err)
	}
	return id
}

func liveIDs(t *testing.T, s *Store) []int64 {
	t.Helper()
	page, err := s.QueryHistory(HistoryQuery{Limit: 200})
	if err != nil {
		t.Fatalf("query history: %v", err)
	}
	ids := make([]int64, 0, len(page))
	for _, m := range page {
		ids = append(ids, m.ID)
	}
	return ids
}

func assertIDs(t *testing.T, got, want []int64) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("ids = %v, want %v", got, want)
	}
	for i := range got {
		if got[i] != want[i] {
			t.Fatalf("ids = %v, want %v", got, want)
		}
	}
}

func TestPruneHistory(t *testing.T) {
	now := time.Now().UnixMilli()
	day := int64(24 * time.Hour / time.Millisecond)

	tests := []struct {
		name    string
		ageDays int
		maxRows int64
		want    []int64
	}{
		{name: "disabled", want: []int64{6, 5, 4, 3, 2, 1}},
		{name: "negative values disable pruning", ageDays: -1, maxRows: -1, want: []int64{6, 5, 4, 3, 2, 1}},
		{name: "age only", ageDays: 3, want: []int64{6, 5, 4, 3}},
		{name: "row cap only", maxRows: 3, want: []int64{6, 5, 4}},
		{name: "age and row cap", ageDays: 3, maxRows: 2, want: []int64{6, 5}},
		{name: "row cap above count", maxRows: 20, want: []int64{6, 5, 4, 3, 2, 1}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			s := openTemp(t)
			ages := []int64{10 * day, 5 * day, 2 * day, day, time.Hour.Milliseconds(), 0}
			for i, age := range ages {
				insertDated(t, s, now-age, fmt.Sprintf("GET /%d HTTP/1.1\r\nHost: x\r\n\r\n", i+1))
			}
			var age time.Duration
			if tc.ageDays > 0 {
				age = time.Duration(tc.ageDays) * 24 * time.Hour
			}
			removed, err := s.PruneHistory(age, tc.maxRows)
			if err != nil {
				t.Fatalf("prune: %v", err)
			}
			wantRemoved := int64(6 - len(tc.want))
			if removed != wantRemoved {
				t.Fatalf("removed = %d, want %d", removed, wantRemoved)
			}
			assertIDs(t, liveIDs(t, s), tc.want)
		})
	}
}

func TestPruneHistoryCleansSearchIndex(t *testing.T) {
	s := openTemp(t)
	now := time.Now().UnixMilli()
	old := insertDated(t, s, now-int64(10*24*time.Hour/time.Millisecond),
		"GET /old HTTP/1.1\r\nHost: x\r\n\r\nneedle")
	recent := insertDated(t, s, now, "GET /new HTTP/1.1\r\nHost: x\r\n\r\nkeeper")

	search := func(term string) []int64 {
		t.Helper()
		page, err := s.QueryHistory(HistoryQuery{
			Filter: "r.id IN (SELECT rowid FROM search_idx WHERE search_idx MATCH ?)",
			Args:   []any{term},
		})
		if err != nil {
			t.Fatalf("search %q: %v", term, err)
		}
		ids := make([]int64, 0, len(page))
		for _, m := range page {
			ids = append(ids, m.ID)
		}
		return ids
	}

	if got := search("needle"); len(got) != 1 || got[0] != old {
		t.Fatalf("before prune search = %v", got)
	}
	if _, err := s.PruneHistory(24*time.Hour, 0); err != nil {
		t.Fatalf("prune: %v", err)
	}
	if got := search("needle"); len(got) != 0 {
		t.Fatalf("stale search hits after prune: %v", got)
	}
	if got := search("keeper"); len(got) != 1 || got[0] != recent {
		t.Fatalf("search after prune = %v", got)
	}
}

func TestStorageInfoAndVacuum(t *testing.T) {
	s := openTemp(t)
	insertDated(t, s, time.Now().UnixMilli(), "GET / HTTP/1.1\r\nHost: x\r\n\r\n")
	insertDated(t, s, time.Now().UnixMilli(), "GET /two HTTP/1.1\r\nHost: x\r\n\r\n")

	info, err := s.StorageInfo()
	if err != nil {
		t.Fatalf("storage info: %v", err)
	}
	if info.Path != s.Path() || info.Requests != 2 || info.SizeBytes <= 0 {
		t.Fatalf("unexpected storage info: %+v", info)
	}
	if err := s.Vacuum(); err != nil {
		t.Fatalf("vacuum: %v", err)
	}
	info, err = s.StorageInfo()
	if err != nil {
		t.Fatalf("storage info after vacuum: %v", err)
	}
	if info.Requests != 2 {
		t.Fatalf("vacuum lost rows: %+v", info)
	}
}
