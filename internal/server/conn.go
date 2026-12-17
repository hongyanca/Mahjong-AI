package server

import (
	"bufio"
	"bytes"
	"encoding/json"
	"io"
	"net"
	"sync"

	"github.com/gorilla/websocket"
)

// Transport abstracts a raw TCP connection or a WebSocket connection.
type Transport interface {
	Send(data []byte) error
	ReadLine() ([]byte, error)
	Close() error
}

// TCPTransport speaks newline-delimited UTF-8 JSON over TCP.
type TCPTransport struct {
	conn   net.Conn
	reader *bufio.Reader
	wmu    sync.Mutex
}

func NewTCPTransport(conn net.Conn) *TCPTransport {
	return &TCPTransport{
		conn:   conn,
		reader: bufio.NewReader(conn),
	}
}

func (t *TCPTransport) Send(data []byte) error {
	t.wmu.Lock()
	defer t.wmu.Unlock()
	_, err := t.conn.Write(data)
	return err
}

func (t *TCPTransport) ReadLine() ([]byte, error) {
	line, err := t.reader.ReadBytes('\n')
	if err != nil {
		return nil, err
	}
	return bytes.TrimRight(line, "\r\n"), nil
}

func (t *TCPTransport) Close() error {
	return t.conn.Close()
}

// WSTransport speaks newline-delimited UTF-8 JSON over WebSocket BinaryMessage frames
// (matching online_game/web_client/js/src/communication.js which uses FileReader.readAsText).
type WSTransport struct {
	conn *websocket.Conn
	wmu  sync.Mutex
	buf  []byte
}

func NewWSTransport(conn *websocket.Conn) *WSTransport {
	return &WSTransport{conn: conn}
}

func (w *WSTransport) Send(data []byte) error {
	w.wmu.Lock()
	defer w.wmu.Unlock()
	return w.conn.WriteMessage(websocket.BinaryMessage, data)
}

func (w *WSTransport) ReadLine() ([]byte, error) {
	for {
		if idx := bytes.IndexByte(w.buf, '\n'); idx >= 0 {
			line := append([]byte(nil), w.buf[:idx]...)
			w.buf = w.buf[idx+1:]
			return bytes.TrimRight(line, "\r"), nil
		}
		_, payload, err := w.conn.ReadMessage()
		if err != nil {
			return nil, err
		}
		w.buf = append(w.buf, payload...)
	}
}

func (w *WSTransport) Close() error {
	return w.conn.Close()
}

// ControlledQueue matches Python's ControlledQueue: ignores unsolicited messages until Fetch() allows one.
type ControlledQueue struct {
	mu       sync.Mutex
	allowPut bool
	ch       chan map[string]any
}

func NewControlledQueue() *ControlledQueue {
	return &ControlledQueue{
		allowPut: true,
		ch:       make(chan map[string]any, 4),
	}
}

func (q *ControlledQueue) Put(msg map[string]any) {
	q.mu.Lock()
	if !q.allowPut {
		q.mu.Unlock()
		return
	}
	q.allowPut = false
	q.mu.Unlock()
	select {
	case q.ch <- msg:
	default:
	}
}

func (q *ControlledQueue) ForcePut(msg map[string]any) {
	select {
	case q.ch <- msg:
	default:
	}
}

func (q *ControlledQueue) Fetch() map[string]any {
	q.mu.Lock()
	q.allowPut = true
	q.mu.Unlock()
	return <-q.ch
}

// Client represents a connected human player, observer, disconnected seat, or AI bot.
type Client struct {
	mu           sync.RWMutex
	transport    Transport
	Username     string
	isAI         bool
	disconnected bool
	queue        *ControlledQueue
}

func NewHumanClient(t Transport, username string) *Client {
	return &Client{
		transport: t,
		Username:  username,
		queue:     NewControlledQueue(),
	}
}

func NewAIClient(username string) *Client {
	return &Client{
		Username: username,
		isAI:     true,
		queue:    NewControlledQueue(),
	}
}

func (c *Client) IsHuman() bool {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return !c.isAI && !c.disconnected && c.transport != nil
}

func (c *Client) IsAI() bool {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.isAI
}

func (c *Client) IsDisconnected() bool {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.disconnected
}

func (c *Client) SetDisconnected() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.disconnected = true
	if c.transport != nil {
		_ = c.transport.Close()
		c.transport = nil
	}
}

func (c *Client) Reconnect(t Transport) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.transport = t
	c.disconnected = false
	c.queue = NewControlledQueue()
}

func (c *Client) SendJSON(v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	b = append(b, '\n')
	return c.SendRaw(b)
}

func (c *Client) SendRaw(b []byte) error {
	c.mu.RLock()
	t := c.transport
	c.mu.RUnlock()
	if t == nil {
		return io.EOF
	}
	return t.Send(b)
}

func (c *Client) ReadLine() ([]byte, error) {
	c.mu.RLock()
	t := c.transport
	c.mu.RUnlock()
	if t == nil {
		return nil, io.EOF
	}
	return t.ReadLine()
}

func (c *Client) Close() {
	c.mu.Lock()
	t := c.transport
	c.transport = nil
	c.mu.Unlock()
	if t != nil {
		_ = t.Close()
	}
}

func (c *Client) ResetQueue() {
	c.mu.Lock()
	c.queue = NewControlledQueue()
	c.mu.Unlock()
}

func (c *Client) PutMessage(msg map[string]any) {
	c.mu.RLock()
	q := c.queue
	c.mu.RUnlock()
	q.Put(msg)
}

func (c *Client) FetchMessage() map[string]any {
	c.mu.RLock()
	q := c.queue
	c.mu.RUnlock()
	return q.Fetch()
}

func sendJSONToTransport(t Transport, v any) {
	b, err := json.Marshal(v)
	if err != nil {
		return
	}
	b = append(b, '\n')
	_ = t.Send(b)
}
