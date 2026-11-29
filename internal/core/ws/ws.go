// Package ws implements the minimal WebSocket framing needed to capture and
// replay frames (RFC 6455). It is not a full WebSocket client; it only reads and
// writes individual frames and performs a one-shot handshake for replay.
package ws

import (
	"bufio"
	"context"
	"crypto/rand"
	"crypto/tls"
	"encoding/base64"
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"strings"
)

// Opcodes.
const (
	OpContinuation byte = 0x0
	OpText         byte = 0x1
	OpBinary       byte = 0x2
	OpClose        byte = 0x8
	OpPing         byte = 0x9
	OpPong         byte = 0xA
)

// Frame is one WebSocket frame. Raw preserves the exact bytes read (including
// the mask) so a captured frame can be forwarded unchanged.
type Frame struct {
	Fin     bool
	Opcode  byte
	Payload []byte // unmasked payload
	Raw     []byte
}

// ReadFrame reads a single frame from br.
func ReadFrame(br *bufio.Reader) (Frame, error) {
	var raw []byte
	b1, err := br.ReadByte()
	if err != nil {
		return Frame{}, err
	}
	raw = append(raw, b1)
	b2, err := br.ReadByte()
	if err != nil {
		return Frame{}, err
	}
	raw = append(raw, b2)

	f := Frame{Fin: b1&0x80 != 0, Opcode: b1 & 0x0f}
	masked := b2&0x80 != 0
	length := uint64(b2 & 0x7f)
	switch length {
	case 126:
		var ext [2]byte
		if _, err := io.ReadFull(br, ext[:]); err != nil {
			return Frame{}, err
		}
		raw = append(raw, ext[:]...)
		length = uint64(binary.BigEndian.Uint16(ext[:]))
	case 127:
		var ext [8]byte
		if _, err := io.ReadFull(br, ext[:]); err != nil {
			return Frame{}, err
		}
		raw = append(raw, ext[:]...)
		length = binary.BigEndian.Uint64(ext[:])
	}
	var key [4]byte
	if masked {
		if _, err := io.ReadFull(br, key[:]); err != nil {
			return Frame{}, err
		}
		raw = append(raw, key[:]...)
	}
	payload := make([]byte, length)
	if _, err := io.ReadFull(br, payload); err != nil {
		return Frame{}, err
	}
	raw = append(raw, payload...)
	if masked {
		for i := range payload {
			payload[i] ^= key[i%4]
		}
	}
	f.Payload = payload
	f.Raw = raw
	return f, nil
}

// WriteFrame writes one frame. When mask is true the payload is masked with a
// random key (client-to-server frames must be masked).
func WriteFrame(w io.Writer, opcode byte, payload []byte, mask bool) error {
	var header []byte
	b1 := byte(0x80) | opcode
	header = append(header, b1)
	maskBit := byte(0)
	if mask {
		maskBit = 0x80
	}
	n := len(payload)
	switch {
	case n < 126:
		header = append(header, maskBit|byte(n))
	case n <= 0xffff:
		header = append(header, maskBit|126, byte(n>>8), byte(n))
	default:
		header = append(header, maskBit|127)
		var ext [8]byte
		binary.BigEndian.PutUint64(ext[:], uint64(n))
		header = append(header, ext[:]...)
	}
	if mask {
		var key [4]byte
		_, _ = rand.Read(key[:])
		header = append(header, key[:]...)
		masked := append([]byte(nil), payload...)
		for i := range masked {
			masked[i] ^= key[i%4]
		}
		payload = masked
	}
	if _, err := w.Write(header); err != nil {
		return err
	}
	_, err := w.Write(payload)
	return err
}

// Target is the origin for a replay handshake.
type Target struct {
	Host string
	Port string
	TLS  bool
	Path string
}

// Replay performs a one-shot WebSocket handshake, sends one masked frame, and
// returns the first response frame.
func Replay(ctx context.Context, target Target, opcode byte, payload []byte) (Frame, error) {
	port := target.Port
	if port == "" {
		if target.TLS {
			port = "443"
		} else {
			port = "80"
		}
	}
	d := net.Dialer{}
	conn, err := d.DialContext(ctx, "tcp", net.JoinHostPort(target.Host, port))
	if err != nil {
		return Frame{}, err
	}
	defer conn.Close()
	if target.TLS {
		tc := tlsClient(conn, target.Host)
		if err := tc.HandshakeContext(ctx); err != nil {
			return Frame{}, err
		}
		conn = tc
	}
	path := target.Path
	if path == "" {
		path = "/"
	}
	keyBytes := make([]byte, 16)
	_, _ = rand.Read(keyBytes)
	key := base64.StdEncoding.EncodeToString(keyBytes)
	req := fmt.Sprintf(
		"GET %s HTTP/1.1\r\nHost: %s\r\nUpgrade: websocket\r\nConnection: Upgrade\r\n"+
			"Sec-WebSocket-Key: %s\r\nSec-WebSocket-Version: 13\r\n\r\n",
		path, target.Host, key,
	)
	if _, err := conn.Write([]byte(req)); err != nil {
		return Frame{}, err
	}
	br := bufio.NewReader(conn)
	status, err := readStatus(br)
	if err != nil {
		return Frame{}, err
	}
	if !strings.Contains(status, "101") {
		return Frame{}, fmt.Errorf("ws: handshake failed: %s", status)
	}
	if err := WriteFrame(conn, opcode, payload, true); err != nil {
		return Frame{}, err
	}
	return ReadFrame(br)
}

func tlsClient(conn net.Conn, host string) *tls.Conn {
	return tls.Client(conn, &tls.Config{
		ServerName:         host,
		NextProtos:         []string{"http/1.1"},
		InsecureSkipVerify: true,
	})
}

func readStatus(br *bufio.Reader) (string, error) {
	line, err := br.ReadString('\n')
	if err != nil {
		return "", err
	}
	status := strings.TrimRight(line, "\r\n")
	for {
		h, err := br.ReadString('\n')
		if err != nil {
			return "", err
		}
		if strings.TrimRight(h, "\r\n") == "" {
			break
		}
	}
	return status, nil
}