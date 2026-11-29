// Package replay implements raw request sending, sessions and collections.
package replay

import (
	"bytes"
	"context"
	"strconv"
	"strings"
	"time"

	"github.com/pallab-js/lantern/internal/core/rawhttp"
	"github.com/pallab-js/lantern/internal/core/store"
)

// Target is the origin a replay session sends to.
type Target struct {
	Host string
	Port string
	TLS  bool
}

// Result is the outcome of a replay send.
type Result struct {
	RequestID   int64  `json:"requestId"`
	Code        int    `json:"code"`
	ReqRaw      []byte `json:"reqRaw"`
	RespRaw     []byte `json:"respRaw"`
	RoundtripMs int64  `json:"roundtripMs"`
}

// Send writes raw bytes to the target via rawhttp, stores the exchange (source
// "replay"), links it to the session history, and returns the result.
func Send(ctx context.Context, st *store.Store, sessionID int64, target Target, raw []byte, autoContentLength bool) (*Result, error) {
	res, err := rawhttp.Send(ctx, rawhttp.Target{
		Host: target.Host, Port: target.Port, TLS: target.TLS,
	}, raw, rawhttp.Options{AutoContentLength: autoContentLength, Timeout: 30 * time.Second})
	if err != nil {
		return nil, err
	}
	code := statusCode(res.RespRaw)
	now := time.Now().UnixMilli()

	reqID, err := st.InsertRequest(store.NewRequest{
		Source: "replay", TLS: target.TLS, Host: target.Host, Port: atoiOr(target.Port, 80),
		Method: methodOf(raw), Path: pathOf(raw), HTTPVer: "HTTP/1.1", Raw: raw, CreatedMs: now,
	})
	if err != nil {
		return nil, err
	}
	if err := st.InsertResponse(store.NewResponse{
		RequestID: reqID, Code: code, Raw: res.RespRaw,
		RoundtripMs: int(res.Roundtrip.Milliseconds()), CreatedMs: time.Now().UnixMilli(),
	}); err != nil {
		return nil, err
	}
	if sessionID != 0 {
		_ = st.AddEntry(sessionID, reqID)
	}
	return &Result{
		RequestID: reqID, Code: code, ReqRaw: raw, RespRaw: res.RespRaw,
		RoundtripMs: res.Roundtrip.Milliseconds(),
	}, nil
}

func statusCode(resp []byte) int {
	line := resp
	if i := bytes.IndexByte(resp, 0x0a); i >= 0 {
		line = resp[:i]
	}
	parts := strings.SplitN(strings.TrimRight(string(line), "\r"), " ", 3)
	if len(parts) < 2 {
		return 0
	}
	code, _ := strconv.Atoi(parts[1])
	return code
}

func methodOf(raw []byte) string {
	line := raw
	if i := bytes.IndexByte(raw, 0x0a); i >= 0 {
		line = raw[:i]
	}
	parts := strings.SplitN(strings.TrimRight(string(line), "\r"), " ", 3)
	if len(parts) < 1 {
		return "GET"
	}
	return parts[0]
}

func pathOf(raw []byte) string {
	line := raw
	if i := bytes.IndexByte(raw, 0x0a); i >= 0 {
		line = raw[:i]
	}
	parts := strings.SplitN(strings.TrimRight(string(line), "\r"), " ", 3)
	if len(parts) < 2 {
		return "/"
	}
	return parts[1]
}

func atoiOr(s string, def int) int {
	if n, err := strconv.Atoi(s); err == nil {
		return n
	}
	return def
}