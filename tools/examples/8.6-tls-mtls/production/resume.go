package main

// 会话复用演示：共用同一个 ClientSessionCache 连两次，第二次应 DidResume=true。
import (
	"crypto/tls"
	"crypto/x509"
	"flag"
	"fmt"
	"os"
	"time"
)

func dial(addr, name string, cache tls.ClientSessionCache) {
	pem, _ := os.ReadFile("root.crt")
	pool := x509.NewCertPool()
	pool.AppendCertsFromPEM(pem)
	cfg := &tls.Config{ServerName: name, RootCAs: pool, ClientSessionCache: cache}
	conn, err := tls.Dial("tcp", addr, cfg)
	if err != nil {
		fmt.Println("握手失败:", err)
		return
	}
	// 会话票据随应用数据一起到达，必须先读一次，客户端缓存才收得到。
	conn.Write([]byte("GET / HTTP/1.0\r\n\r\n"))
	buf := make([]byte, 64)
	conn.Read(buf)
	time.Sleep(200 * time.Millisecond)
	st := conn.ConnectionState()
	conn.Close()
	ver := map[uint16]string{tls.VersionTLS12: "TLS1.2", tls.VersionTLS13: "TLS1.3"}[st.Version]
	fmt.Printf("version=%s resumed=%t peerCerts=%d\n", ver, st.DidResume, len(st.PeerCertificates))
}

func main() {
	addr := flag.String("addr", "127.0.0.1:18443", "地址")
	flag.Parse()
	cache := tls.NewLRUClientSessionCache(4)
	fmt.Println("第一次（完整握手）：")
	dial(*addr, "api.example.test", cache)
	// TLS 1.3 会话票据在新会话建立后由服务端异步送达，等一拍再复用。
	time.Sleep(200 * time.Millisecond)
	fmt.Println("第二次（复用同一进程缓存）：")
	dial(*addr, "api.example.test", cache)
}
