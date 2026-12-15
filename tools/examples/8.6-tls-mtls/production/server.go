package main

// 生产版服务端：真实 crypto/tls，加载叶+中间链，按参数开关 TLS 版本与 mTLS。
// 用法：server.go -cert fullchain.pem -key leaf.key [-tls12] [-mtls] -addr 127.0.0.1:18443

import (
	"crypto/tls"
	"crypto/x509"
	"flag"
	"fmt"
	"net/http"
	"os"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:18443", "监听地址")
	certFile := flag.String("cert", "fullchain.pem", "证书链文件（叶在前，中间在后）")
	keyFile := flag.String("key", "leaf.key", "私钥文件")
	tls12 := flag.Bool("tls12", false, "只用 TLS 1.2")
	mtls := flag.Bool("mtls", false, "要求客户端证书")
	flag.Parse()

	pair, err := tls.LoadX509KeyPair(*certFile, *keyFile)
	if err != nil {
		fmt.Println("加载证书失败:", err)
		os.Exit(1)
	}

	cfg := &tls.Config{Certificates: []tls.Certificate{pair}, MinVersion: tls.VersionTLS13}
	if *tls12 {
		cfg.MinVersion = tls.VersionTLS12
		cfg.MaxVersion = tls.VersionTLS12
	}
	if *mtls {
		// 客户端证书由中间 CA 签发，信任库要含中间证书才能验签。
		pem, err := os.ReadFile("intermediate.crt")
		if err != nil {
			panic(err)
		}
		pool := x509.NewCertPool()
		pool.AppendCertsFromPEM(pem)
		cfg.ClientCAs = pool
		cfg.ClientAuth = tls.RequireAndVerifyClientCert
	}

	srv := &http.Server{
		Addr:      *addr,
		TLSConfig: cfg,
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			fmt.Fprintln(w, "OK tls86")
		}),
	}
	fmt.Println("serving", *addr, "min=", cfg.MinVersion, "mtls=", *mtls)
	if err := srv.ListenAndServeTLS("", ""); err != nil {
		fmt.Println("serve:", err)
		os.Exit(1)
	}
}
