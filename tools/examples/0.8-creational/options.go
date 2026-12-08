package main

import "time"

// Client 参数多，是 options 的典型现场：4 个参数里有 3 个日常不传。
type Client struct {
	addr    string
	timeout time.Duration
	retries int
	tls     bool
	tags    []string
}

// ---- 写法 A：位置参数 ----
func NewClientArgs(addr string, timeout time.Duration, retries int, tls bool) *Client {
	return &Client{addr: addr, timeout: timeout, retries: retries, tls: tls}
}

// ---- 写法 B：functional options ----
type Option func(*Client)

func WithTimeout(d time.Duration) Option { return func(c *Client) { c.timeout = d } }
func WithRetries(n int) Option           { return func(c *Client) { c.retries = n } }
func WithTLS() Option                    { return func(c *Client) { c.tls = true } }
func WithTags(t ...string) Option        { return func(c *Client) { c.tags = append(c.tags, t...) } }

func NewClient(addr string, opts ...Option) *Client {
	c := &Client{addr: addr, timeout: 3 * time.Second} // 默认值只写这一次
	for _, o := range opts {
		o(c)
	}
	return c
}

// ---- 写法 C：链式 Builder ----
type Builder struct{ c Client }

func NewBuilder(addr string) *Builder {
	return &Builder{c: Client{addr: addr, timeout: 3 * time.Second}}
}

func (b *Builder) Timeout(d time.Duration) *Builder { b.c.timeout = d; return b }
func (b *Builder) Retries(n int) *Builder           { b.c.retries = n; return b }
func (b *Builder) TLS() *Builder                    { b.c.tls = true; return b }
func (b *Builder) Build() (*Client, error) {
	if b.c.addr == "" {
		return nil, errEmptyAddr
	}
	return &b.c, nil
}
