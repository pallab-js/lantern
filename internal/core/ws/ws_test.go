package ws

import (
	"bufio"
	"bytes"
	"context"
	"io"
	"net"
	"strings"
	"testing"
	"time"
)

func TestFrameRoundtrip(t *testing.T) {
	var buf bytes.Buffer
	if err := WriteFrame(&buf, OpText, []byte("hello"), true); err != nil {
		t.Fatal(err)
	}
	f, err := ReadFrame(bufio.NewReader(&buf))
	if err != nil {
		t.Fatal(err)
	}
	if f.Opcode != OpText || string(f.Payload) != "hello" {
		t.Fatalf("frame = %+v", f)
	}
	if len(f.Raw) == 0 {
		t.Fatal("raw bytes not preserved")
	}
}

func TestReadLargeFrame(t *testing.T) {
	payload := bytes.Repeat([]byte("x"), 70000)
	var buf bytes.Buffer
	if err := WriteFrame(&buf, OpBinary, payload, false); err != nil {
		t.Fatal(err)
	}
	f, err := ReadFrame(bufio.NewReader(&buf))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(f.Payload, payload) {
		t.Fatalf("payload mismatch: got %d bytes", len(f.Payload))
	}
}

func TestReplayHandshake(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go func() {
		c, err := ln.Accept()
		if err != nil {
			return
		}
		defer c.Close()
		br := bufio.NewReader(c)
		_, _ = br.ReadString('\n') // request line
		for {
			h, err := br.ReadString('\n')
			if err != nil || strings.TrimRight(h, "\r\n") == "" {
				break
			}
		}
		_, _ = c.Write([]byte("HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\n\r\n"))
		if _, err := ReadFrame(br); err != nil {
			return
		}
		_ = WriteFrame(c, OpText, []byte("pong"), false)
	}()

	host, port, _ := net.SplitHostPort(ln.Addr().String())
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	f, err := Replay(ctx, Target{Host: host, Port: port, Path: "/ws"}, OpText, []byte("ping"))
	if err != nil {
		t.Fatal(err)
	}
	if string(f.Payload) != "pong" {
		t.Fatalf("payload = %q", f.Payload)
	}
}

var _ = io.EOF