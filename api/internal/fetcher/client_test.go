package fetcher

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"io"
	"net"
	"path/filepath"
	"testing"
	"time"
)

func TestClient_FragmentedResponse(t *testing.T) {
	socketPath := filepath.Join(t.TempDir(), "test.sock")
	ln, err := net.Listen("unix", socketPath)
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()

	go func() {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer conn.Close()

		header := make([]byte, 4)
		if _, err := io.ReadFull(conn, header); err != nil {
			return
		}
		reqBody := make([]byte, binary.BigEndian.Uint32(header))
		if _, err := io.ReadFull(conn, reqBody); err != nil {
			return
		}

		data, _ := json.Marshal(Track{ID: "42", Title: "Test", FilePath: "/tmp/x.mp3"})
		body, _ := json.Marshal(map[string]any{"ok": true, "data": json.RawMessage(data)})
		respHeader := make([]byte, 4)
		binary.BigEndian.PutUint32(respHeader, uint32(len(body)))

		conn.Write(respHeader[:1])
		time.Sleep(20 * time.Millisecond)
		conn.Write(respHeader[1:])

		mid := len(body) / 2
		conn.Write(body[:mid])
		time.Sleep(20 * time.Millisecond)
		conn.Write(body[mid:])
	}()

	c := NewClient(socketPath)
	defer c.close()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	track, err := c.GetRandomTrack(ctx)
	if err != nil {
		t.Fatalf("GetRandomTrack failed: %v", err)
	}
	if track.ID != "42" {
		t.Errorf("track ID = %q, want 42", track.ID)
	}
}
