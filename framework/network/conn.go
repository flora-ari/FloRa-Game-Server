package network

import (
	"bufio"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"time"

	"github.com/gorilla/websocket"
	"golang.org/x/net/websocket"
)

// 当对等节点宣布负载超过配置限制时，返回 ErrPacketTooLarge
var ErrPacketTooLarge = errors.New("network: packet too large")

// Conn 是一种基于消息的连接；TCP 和 WebSocket 都实现了它
// 因此，该层以上的所有内容都是与传输无关的
// ReadMessage 必须由单个协程调用,所以 WriteMessage 也必须由一个
// 单个 （可能不同的）协程
type Conn interface {
	ReadMessage() ([]byte, error)
	WriteMessage(payload []byte) error
	SetReadDeadline(t time.Time) error
	SetWriteDeadline(t time.Time) error
	RemoteAddr() net.Addr
	Close() error
}

// ------------------------------------
// TCP
type tcpConn struct {
	conn    net.Conn
	reader  *bufio.Reader
	maxSize int
	header  [4]byte
}

// NewTCPConn 用长度前缀格式化一个 net.Conn
func NewTCPConn(c net.Conn, maxSize int) Conn {
	if maxSize <= 0 {
		maxSize = DefaultMaxPacketSize
	}
	if tc, ok := c.(*net.TCPConn); ok {
		_ = tc.SetNoDelay(true) // 游戏对延迟敏感
	}
	return &tcpConn{conn: c, reader: bufio.NewReaderSize(c, 8*1024), maxSize: maxSize}
}

func (c *tcpConn) ReadMessage() ([]byte, error) {
	if _, err := io.ReadFull(c.reader, c.header[:]); err != nil {
		return nil, err
	}

	n := binary.BigEndian.Uint32(c.header[:])
	if int64(n) > int64(c.maxSize) {
		return nil, fmt.Errorf("%w: %d > %d", ErrPacketTooLarge, n, c.maxSize)
	}

	buf := make([]byte, n)
	if _, err := io.ReadFull(c.reader, buf); err != nil {
		return nil, err
	}
	return buf, nil
}

func (c *tcpConn) WriteMessage(payload []byte) error {
	if len(payload) > c.maxSize {
		return fmt.Errorf("%w: %d > %d", ErrPacketTooLarge, len(payload), c.maxSize)
	}

	var header [4]byte
	binary.BigEndian.PutUint32(header[:], uint32(len(payload)))
	bufs := net.Buffers{header[:], payload}
	_, err := bufs.WriteTo(c.conn)
	return err
}

func (c *tcpConn) SetReadDeadline(t time.Time) error {
	return c.conn.SetReadDeadline(t)
}
func (c *tcpConn) SetWriteDeadline(t time.Time) error {
	return c.conn.SetWriteDeadline(t)
}
func (c *tcpConn) RemoteAddr() net.Addr {
	return c.conn.RemoteAddr()
}
func (c *tcpConn) Close() error {
	return c.conn.Close()
}

// -----------------------------------------------------
// WebSocket
type wsConn struct {
	conn *websocket.Conn
}

// NewWSConn 包装了一个 gorilla websocket 连接.每个二进制消息是一个负载
func NewWSConn(c *websocket.Conn, maxSize int) Conn {
	if maxSize <= 0 {
		maxSize = DefaultMaxPacketSize
	}
	c.setReadLimit(int64(maxSize))
	return &wsConn{conn: c}
}

func (c *wsConn) ReadMessage() ([]byte, error) {
	for {
		mt, data, err := c.conn.ReadMessage()
		if err != nil {
			return nil, err
		}

		if mt == websocket.BinaryMessage {
			return data, nil
		}
		// 文本消息不属于协议的一部分；请忽略它们
	}
}

func (c *wsConn) WriteMessage(payload []byte) error {
	return &c.conn.WriteMessage(websocket.BinaryMessage, payload)
}

func (c *wsConn) SetReadDeadline(t time.Time) error {
	return c.conn.SetReadDeadline(t)
}
func (c *wsConn) SetWriteDeadline(t time.Time) error {
	return c.conn.SetWriteDeadline(t)
}
func (c *wsConn) RemoteAddr() net.Addr {
	return c.conn.RemoteAddr()
}
func (c *wsConn) Close() error {
	return c.conn.Close()
}

//------------------------------------------------------
// 客户端拨号器 （由机器人客户端和测试程序使用）

// DialTCP 打开一个帧化的 TCP 连接
func DialTCP(addr string, maxSize int, timeout time.Duration) (Conn, error) {
	c, err := net.DialTimeout("tcp", addr, timeout)
	if err != nil {
		return nil, err
	}
	return NewTCPConn(c, maxSize), nil
}

// DialWS 打开一个 WebSocket 连接，例如： url="ws://127.0.0.1:17001/"。url="ws://127.0.0.1:7001/"
func DialWS(url string, maxSize int, timeout time.Duration) (Conn, error) {
	d := websocket.Dialer{HandshakeTimeout: timeout}
	c, _, err := d.Dial(url, nil)
	if err != nil {
		return nil, err
	}
	return NewWSConn(c, maxSize), nil
}
