// 连接复用：同样 200 次请求，「每请求一次 TLS 握手」和「4 条连接复用」差多少？
package main

import (
	"bufio"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"fmt"
	"io"
	"math/big"
	"net"
	"sync/atomic"
	"time"
)

func selfSigned() tls.Certificate {
	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	tpl := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: "internal.luban.local"},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
		DNSNames:     []string{"internal.luban.local"},
	}
	der, _ := x509.CreateCertificate(rand.Reader, tpl, tpl, &key.PublicKey, key)
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}
}

func main() {
	// 服务端：Accept 返回时 TLS 握手已完成，所以 accept 次数 = 握手次数。
	cert := selfSigned()
	ln, err := tls.Listen("tcp", "127.0.0.1:0", &tls.Config{Certificates: []tls.Certificate{cert}})
	if err != nil {
		panic(err)
	}
	var handshakes int64
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			atomic.AddInt64(&handshakes, 1)
			go func(c net.Conn) {
				defer c.Close()
				br := bufio.NewReader(c)
				for {
					if _, err := br.ReadString('\n'); err != nil {
						return
					}
					io.WriteString(c, "ok\n")
				}
			}(c)
		}
	}()

	addr := ln.Addr().String()
	cfg := &tls.Config{InsecureSkipVerify: true}
	const reqs = 200

	// 方式一：每次请求新建连接（等价于没有连接池的 HTTP/1.0）。
	atomic.StoreInt64(&handshakes, 0)
	start := time.Now()
	for i := 0; i < reqs; i++ {
		c, err := tls.Dial("tcp", addr, cfg)
		if err != nil {
			panic(err)
		}
		io.WriteString(c, "req\n")
		bufio.NewReader(c).ReadString('\n')
		c.Close()
	}
	d1, h1 := time.Since(start), atomic.LoadInt64(&handshakes)

	// 方式二：4 条长连接，每条发 50 次。
	atomic.StoreInt64(&handshakes, 0)
	start = time.Now()
	for i := 0; i < 4; i++ {
		c, err := tls.Dial("tcp", addr, cfg)
		if err != nil {
			panic(err)
		}
		br := bufio.NewReader(c)
		for j := 0; j < reqs/4; j++ {
			io.WriteString(c, "req\n")
			br.ReadString('\n')
		}
		c.Close()
	}
	d2, h2 := time.Since(start), atomic.LoadInt64(&handshakes)

	fmt.Printf("每请求新建连接：%d 次请求 → %d 次握手，耗时 %v（每次 %v）\n", reqs, h1, d1.Round(time.Millisecond), (d1 / reqs).Round(time.Microsecond))
	fmt.Printf("4 条连接复用：  %d 次请求 → %d 次握手，耗时 %v（每次 %v）\n", reqs, h2, d2.Round(time.Millisecond), (d2 / reqs).Round(time.Microsecond))
}
