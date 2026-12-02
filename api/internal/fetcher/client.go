package fetcher

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"net"
	"sync"
	"time"
)

type Track struct {
	ID          string   `json:"id"`
	Title       string   `json:"title"`
	Artists     []string `json:"artists"`
	CoverURI    *string  `json:"cover_uri"`
	FilePath    string   `json:"file_path"`
	BitrateKbps int      `json:"bitrate_kbps"`
	Codec       string   `json:"codec"`
	DurationMs  int      `json:"duration_ms"`
}

type Client struct {
	socketPath string
	mu         sync.Mutex
	conn       net.Conn
}

func NewClient(socketPath string) *Client {
	return &Client{socketPath: socketPath}
}

func (c *Client) connect() error {
	if c.conn != nil {
		return nil
	}
	conn, err := net.DialTimeout("unix", c.socketPath, 2*time.Second)
	if err != nil {
		return fmt.Errorf("dial unix socket: %w", err)
	}
	c.conn = conn
	return nil
}

func (c *Client) close() {
	if c.conn != nil {
		c.conn.Close()
		c.conn = nil
	}
}

func (c *Client) call(ctx context.Context, req, resp any) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	if err := c.connect(); err != nil {
		return err
	}

	deadline, ok := ctx.Deadline()
	if !ok {
		deadline = time.Now().Add(30 * time.Second)
	}
	c.conn.SetDeadline(deadline)

	reqBody, err := json.Marshal(req)
	if err != nil {
		return fmt.Errorf("marshal request: %w", err)
	}

	header := make([]byte, 4)
	binary.BigEndian.PutUint32(header, uint32(len(reqBody)))
	if _, err := c.conn.Write(header); err != nil {
		c.close()
		return fmt.Errorf("write header: %w", err)
	}
	if _, err := c.conn.Write(reqBody); err != nil {
		c.close()
		return fmt.Errorf("write body: %w", err)
	}

	if _, err := c.conn.Read(header); err != nil {
		c.close()
		return fmt.Errorf("read response header: %w", err)
	}
	length := binary.BigEndian.Uint32(header)
	if length == 0 || length > 10*1024*1024 {
		c.close()
		return fmt.Errorf("invalid response length: %d", length)
	}

	buf := make([]byte, length)
	if _, err := readFull(c.conn, buf); err != nil {
		c.close()
		return fmt.Errorf("read response body: %w", err)
	}

	var envelope struct {
		OK    bool            `json:"ok"`
		Data  json.RawMessage `json:"data"`
		Error string          `json:"error"`
	}
	if err := json.Unmarshal(buf, &envelope); err != nil {
		return fmt.Errorf("parse envelope: %w", err)
	}
	if !envelope.OK {
		return fmt.Errorf("fetcher error: %s", envelope.Error)
	}
	if err := json.Unmarshal(envelope.Data, resp); err != nil {
		return fmt.Errorf("parse data: %w", err)
	}
	return nil
}

func readFull(conn net.Conn, buf []byte) (int, error) {
	n := 0
	for n < len(buf) {
		nn, err := conn.Read(buf[n:])
		if err != nil {
			return n, err
		}
		n += nn
	}
	return n, nil
}

func (c *Client) GetRandomTrack(ctx context.Context) (*Track, error) {
	req := map[string]any{"action": "random_track"}
	var track Track
	if err := c.call(ctx, req, &track); err != nil {
		return nil, err
	}
	return &track, nil
}
