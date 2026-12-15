package main

// 生产版客户端：真实 crypto/tls 校验证书链、打印协商版本与握手结果。
// 用法：client.go -addr 127.0.0.1:18443 [-servername api.example.test] [-nocertcheck] [-session file] [-clientcert]

import (
	"crypto/tls"
	"crypto/x509"
	"flag"
	"fmt"
	"io"
	"os"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:18443", "服务端地址")
	name := flag.String("servername", "api.example.test", "SNI / 校验名")
	noCheck := flag.Bool("nocertcheck", false, "跳过校验（演示风险）")
	clientCert := flag.Bool("clientcert", false, "带客户端证书（mTLS）")
	flag.Parse()

	cfg := &tls.Config{ServerName: *name}
	if !*noCheck {
		pem, err := os.ReadFile("root.crt")
		if err != nil {
			panic(err)
		}
		pool := x509.NewCertPool()
		pool.AppendCertsFromPEM(pem)
		cfg.RootCAs = pool
	} else {
		cfg.InsecureSkipVerify = true
	}
	if *clientCert {
		pair, err := tls.LoadX509KeyPair("client.crt", "client.key")
		if err != nil {
			panic(err)
		}
		cfg.Certificates = []tls.Certificate{pair}
	}

	conn, err := tls.Dial("tcp", *addr, cfg)
	if err != nil {
		fmt.Println("握手失败:", err)
		os.Exit(1)
	}
	defer conn.Close()
	state := conn.ConnectionState()
	ver := map[uint16]string{tls.VersionTLS12: "TLS1.2", tls.VersionTLS13: "TLS1.3"}[state.Version]
	verified := "否"
	if state.VerifiedChains != nil {
		verified = "是"
	}
	fmt.Printf("握手成功 version=%s resumed=%t peerCerts=%d 校验通过=%s\n",
		ver, state.DidResume, len(state.PeerCertificates), verified)

	conn.Write([]byte("GET / HTTP/1.0\r\n\r\n"))
	buf := make([]byte, 64)
	n, err := conn.Read(buf)
	if err != nil {
		fmt.Printf("读响应失败: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("响应: %s", buf[:n])
	_ = io.Discard
}
