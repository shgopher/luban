package main

// Server 是「参数多、大多数有默认值」的典型：真去写 Builder，
// 就会多出 Builder 类型、Build() 方法和一堆 SetXxx。
type Server struct {
	Addr        string
	ReadTimeout int // 秒
	MaxConns    int
	EnableTLS   bool
}

// Option 就是那层「一档隔板」：一个函数值，改的是「怎么拼装」。
type Option func(*Server)

func WithAddr(addr string) Option    { return func(s *Server) { s.Addr = addr } }
func WithReadTimeout(sec int) Option { return func(s *Server) { s.ReadTimeout = sec } }
func WithMaxConns(n int) Option      { return func(s *Server) { s.MaxConns = n } }
func WithTLS() Option                { return func(s *Server) { s.EnableTLS = true } }

// NewServer 先铺默认值，再让选项逐个改；零值有意义，所以不用中间态。
func NewServer(opts ...Option) *Server {
	s := &Server{Addr: ":8080", ReadTimeout: 5, MaxConns: 100}
	for _, o := range opts {
		o(s)
	}
	return s
}
