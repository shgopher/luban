// Package redisx 是一个只够本节用的小型 Redis 客户端（RESP 协议，纯标准库）。
// 生产里请直接用 github.com/redis/go-redis/v9；这里不引第三方库，是为了让示例离线可跑。
package redisx

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Client 带一个极简空闲连接池：避免每个请求、每个召回通道都重新建 TCP 连接和解析服务名。
type Client struct {
	Addr string

	mu   sync.Mutex
	idle []net.Conn
}

// Error 是 Redis 返回的错误回复（以 - 开头那一行）。
type Error string

func (e Error) Error() string { return string(e) }

func (c *Client) acquire(ctx context.Context) (net.Conn, error) {
	c.mu.Lock()
	if n := len(c.idle); n > 0 {
		conn := c.idle[n-1]
		c.idle = c.idle[:n-1]
		c.mu.Unlock()
		if dl, ok := ctx.Deadline(); ok {
			_ = conn.SetDeadline(dl)
		}
		return conn, nil
	}
	c.mu.Unlock()

	d := net.Dialer{Timeout: 300 * time.Millisecond}
	conn, err := d.DialContext(ctx, "tcp", c.Addr)
	if err != nil {
		return nil, err
	}
	if dl, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(dl)
	}
	return conn, nil
}

func (c *Client) release(conn net.Conn, ok bool) {
	if !ok {
		_ = conn.Close()
		return
	}
	_ = conn.SetDeadline(time.Time{})
	c.mu.Lock()
	if len(c.idle) < 16 {
		c.idle = append(c.idle, conn)
		c.mu.Unlock()
		return
	}
	c.mu.Unlock()
	_ = conn.Close()
}

func encodeCmd(w *bufio.Writer, args []string) error {
	if _, err := fmt.Fprintf(w, "*%d\r\n", len(args)); err != nil {
		return err
	}
	for _, a := range args {
		if _, err := fmt.Fprintf(w, "$%d\r\n%s\r\n", len(a), a); err != nil {
			return err
		}
	}
	return nil
}

func readReply(r *bufio.Reader) (any, error) {
	line, err := r.ReadString('\n')
	if err != nil {
		return nil, err
	}
	line = strings.TrimSuffix(strings.TrimSuffix(line, "\n"), "\r")
	if line == "" {
		return nil, errors.New("redis: empty reply")
	}
	switch line[0] {
	case '+':
		return line[1:], nil
	case '-':
		return nil, Error(line[1:])
	case ':':
		return strconv.ParseInt(line[1:], 10, 64)
	case '$':
		n, err := strconv.Atoi(line[1:])
		if err != nil {
			return nil, err
		}
		if n < 0 {
			return nil, nil
		}
		buf := make([]byte, n+2)
		if _, err := io.ReadFull(r, buf); err != nil {
			return nil, err
		}
		return string(buf[:n]), nil
	case '*':
		n, err := strconv.Atoi(line[1:])
		if err != nil {
			return nil, err
		}
		if n < 0 {
			return nil, nil
		}
		arr := make([]any, n)
		for i := range arr {
			v, err := readReply(r)
			if err != nil {
				return nil, err
			}
			arr[i] = v
		}
		return arr, nil
	}
	return nil, fmt.Errorf("redis: unknown reply %q", line)
}

// Do 发一条命令并读一个回复。
func (c *Client) Do(ctx context.Context, args ...string) (any, error) {
	conn, err := c.acquire(ctx)
	if err != nil {
		return nil, err
	}
	w := bufio.NewWriter(conn)
	if err := encodeCmd(w, args); err != nil {
		c.release(conn, false)
		return nil, err
	}
	if err := w.Flush(); err != nil {
		c.release(conn, false)
		return nil, err
	}
	v, err := readReply(bufio.NewReader(conn))
	if err != nil {
		c.release(conn, false)
		return nil, err
	}
	c.release(conn, true)
	return v, nil
}

// Pipeline 在一条连接上连发多条命令，再依次读回复（批量取特征/灌数据用）。
func (c *Client) Pipeline(ctx context.Context, cmds [][]string) ([]any, error) {
	conn, err := c.acquire(ctx)
	if err != nil {
		return nil, err
	}
	w := bufio.NewWriter(conn)
	for _, cmd := range cmds {
		if err := encodeCmd(w, cmd); err != nil {
			c.release(conn, false)
			return nil, err
		}
	}
	if err := w.Flush(); err != nil {
		c.release(conn, false)
		return nil, err
	}
	r := bufio.NewReader(conn)
	out := make([]any, len(cmds))
	for i := range cmds {
		v, err := readReply(r)
		if err != nil {
			c.release(conn, false)
			return nil, err
		}
		out[i] = v
	}
	c.release(conn, true)
	return out, nil
}

// ToString 把回复转成字符串；不是字符串时返回空串。
func ToString(v any) string {
	s, _ := v.(string)
	return s
}

// ToStrings 把数组回复转成字符串切片（nil 元素跳过）。
func ToStrings(v any) []string {
	arr, ok := v.([]any)
	if !ok {
		return nil
	}
	out := make([]string, 0, len(arr))
	for _, x := range arr {
		if s, ok := x.(string); ok {
			out = append(out, s)
		}
	}
	return out
}
