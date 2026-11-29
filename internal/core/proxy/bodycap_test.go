package proxy

import (
	"testing"
)

func TestCapStoredRaw(t *testing.T) {
	const request = "POST /upload HTTP/1.1\r\nHost: example.com\r\nContent-Length: 10\r\n\r\n0123456789"
	const response = "HTTP/1.1 200 OK\r\nContent-Length: 6\r\n\r\nhello!"

	tests := []struct {
		name string
		raw  string
		max  int64
		want string
	}{
		{name: "disabled", raw: request, max: 0, want: request},
		{name: "negative disabled", raw: request, max: -1, want: request},
		{name: "at the cap", raw: request, max: int64(len(request)), want: request},
		{name: "body below cap", raw: request, max: 30, want: request},
		{
			name: "truncates request body and fixes content length",
			raw:  request, max: 4,
			want: "POST /upload HTTP/1.1\r\nHost: example.com\r\nContent-Length: 4\r\n\r\n0123",
		},
		{
			name: "truncates response body and fixes content length",
			raw:  response, max: 2,
			want: "HTTP/1.1 200 OK\r\nContent-Length: 2\r\n\r\nhe",
		},
		{
			name: "keeps a header-only message intact",
			raw:  "GET / HTTP/1.1\r\nHost: example.com\r\n\r\n", max: 4,
			want: "GET / HTTP/1.1\r\nHost: example.com\r\n\r\n",
		},
		{
			name: "truncates without a content length header",
			raw:  "GET / HTTP/1.1\r\nHost: example.com\r\n\r\n0123456789", max: 3,
			want: "GET / HTTP/1.1\r\nHost: example.com\r\n\r\n012",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := string(capStoredRaw([]byte(tc.raw), tc.max))
			if got != tc.want {
				t.Fatalf("capStoredRaw() = %q, want %q", got, tc.want)
			}
		})
	}
}
