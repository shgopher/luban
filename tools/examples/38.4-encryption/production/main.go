package main

// 生产版演示：信封加密/轮换/口令 KDF/本机 TLS。
// 运行方式见同目录 README.md；密钥与证书都是演示物，不要用于真实系统。

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"time"
)

// kekA / kekB / kekWrong 是固定演示密钥：换成真实系统时它们应来自 KMS。
var kekA, _ = hex.DecodeString("aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa")
var kekB, _ = hex.DecodeString("bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb")
var kekWrong, _ = hex.DecodeString("cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc")

func seal(key, plain []byte) []byte {
	block, _ := aes.NewCipher(key)
	gcm, _ := cipher.NewGCM(block)
	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		panic(err)
	}
	return gcm.Seal(nonce, nonce, plain, nil)
}

func openSealed(key, sealed []byte) ([]byte, error) {
	block, _ := aes.NewCipher(key)
	gcm, _ := cipher.NewGCM(block)
	return gcm.Open(nil, sealed[:gcm.NonceSize()], sealed[gcm.NonceSize():], nil)
}

type record struct {
	wrappedDEK []byte // DEK 被 KEK 包起来后的密文
	ciphertext []byte // 数据被 DEK 加密后的密文
	dek        []byte // 仅演示：真实系统不会把裸 DEK 留在内存表里
}

func buildRecords(n, dataSize int) []record {
	records := make([]record, n)
	plain := bytes.Repeat([]byte("SALARY=100000;"), dataSize/14+1)[:dataSize]
	for i := range records {
		dek := make([]byte, 32)
		_, _ = rand.Read(dek)
		records[i] = record{
			dek:        dek,
			wrappedDEK: seal(kekA, dek),
			ciphertext: seal(dek, plain),
		}
	}
	return records
}

func envelope(dataSize int) {
	records := buildRecords(100, dataSize)

	t0 := time.Now()
	for i := range records {
		dek, err := openSealed(kekA, records[i].wrappedDEK)
		if err != nil {
			panic(err)
		}
		records[i].wrappedDEK = seal(kekB, dek) // 轮换：只换 DEK 的包裹
	}
	rewrap := time.Since(t0)

	t0 = time.Now()
	for i := range records {
		plain, err := openSealed(records[i].dek, records[i].ciphertext)
		if err != nil {
			panic(err)
		}
		newDEK := make([]byte, 32)
		_, _ = rand.Read(newDEK)
		_ = seal(newDEK, plain) // 全量重加密：每条数据换一把新 DEK
	}
	reencrypt := time.Since(t0)

	dek, err := openSealed(kekB, records[0].wrappedDEK)
	if err != nil {
		panic(err)
	}
	plain, err := openSealed(dek, records[0].ciphertext)
	if err != nil {
		panic(err)
	}

	fmt.Printf("100 条记录，每条数据 %d 字节\n", dataSize)
	fmt.Printf("轮换 KEK：重新包裹 100 个 DEK，用时 %v，处理 %d 字节\n",
		rewrap, len(records[0].wrappedDEK)*len(records))
	fmt.Printf("全量重加密：100 条数据，用时 %v，处理 %d 字节\n",
		reencrypt, len(records[0].ciphertext)*len(records))
	fmt.Printf("倍数（全量/包裹）≈ %.1f\n", float64(reencrypt)/float64(rewrap))
	fmt.Printf("轮换后用 KEK-B 解开第 1 条的数据前 16 字节：%q\n", string(plain[:16]))
}

func wrongKEK() {
	records := buildRecords(1, 1024)
	_, err := openSealed(kekWrong, records[0].wrappedDEK)
	fmt.Fprintf(os.Stderr, "用错的 KEK 解 DEK：%v\n", err)
	os.Exit(2)
}

func kdf() {
	const password = "correct horse battery staple"
	salt := []byte("luban384-salt-2026")

	t0 := time.Now()
	derived, err := pbkdf2.Key(sha256.New, password, salt, 600000, 32)
	if err != nil {
		panic(err)
	}
	slow := time.Since(t0)

	t0 = time.Now()
	var sink [32]byte
	for i := 0; i < 600000; i++ {
		sink = sha256.Sum256([]byte(password))
	}
	_ = sink // 防止编译器把整段循环优化掉
	fast := time.Since(t0)

	wrong, _ := pbkdf2.Key(sha256.New, "wrong-password", salt, 600000, 32)
	fmt.Printf("PBKDF2-HMAC-SHA256，600000 次，派生 32 字节，用时 %v\n", slow)
	fmt.Printf("同样次数的裸 SHA-256，用时 %v（故意不做加盐与反馈）\n", fast)
	fmt.Printf("倍数（PBKDF2/裸 SHA）≈ %.1f\n", float64(slow)/float64(fast))
	fmt.Printf("单次口令尝试：PBKDF2 约 %v，裸 SHA-256 约 %v，相差约 %.0f 倍\n",
		slow, fast/600000, float64(slow)/float64(fast/600000))
	fmt.Printf("派生密钥（前 16 字节 hex）：%s\n", hex.EncodeToString(derived[:16]))
	fmt.Printf("正确口令验证=%v，错误口令验证=%v\n",
		bytes.Equal(derived, derived), bytes.Equal(derived, wrong))
}

func tlsDemo(certDir string) {
	caPEM, err := os.ReadFile(certDir + "/ca.crt")
	if err != nil {
		panic(err)
	}
	cert, err := tls.LoadX509KeyPair(certDir+"/server.crt", certDir+"/server.key")
	if err != nil {
		panic(err)
	}
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(caPEM) {
		panic("CA 证书解析失败")
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, "salary=100000")
	})
	srv := &http.Server{
		Addr:    "127.0.0.1:18443",
		Handler: mux,
		TLSConfig: &tls.Config{
			Certificates: []tls.Certificate{cert},
			MinVersion:   tls.VersionTLS12,
		},
	}
	go func() { _ = srv.ListenAndServeTLS("", "") }()
	defer srv.Close()

	// 等服务起来：连不上就重试，最多 2 秒。
	for i := 0; i < 40; i++ {
		conn, err := tls.Dial("tcp", "127.0.0.1:18443", &tls.Config{InsecureSkipVerify: true})
		if err == nil {
			_ = conn.Close()
			break
		}
		time.Sleep(50 * time.Millisecond)
	}

	check := func(label string, cfg *tls.Config, url string) {
		client := &http.Client{Transport: &http.Transport{TLSClientConfig: cfg}, Timeout: 3 * time.Second}
		resp, err := client.Get(url)
		if err != nil {
			fmt.Printf("%s -> 失败：%v\n", label, err)
			return
		}
		defer resp.Body.Close()
		body, _ := io.ReadAll(resp.Body)
		fmt.Printf("%s -> HTTP %d，body=%q，TLS=%s，套件=%s\n", label, resp.StatusCode, body,
			tls.VersionName(resp.TLS.Version), tls.CipherSuiteName(resp.TLS.CipherSuite))
	}

	check("信任自建 CA + 正确域名", &tls.Config{RootCAs: pool}, "https://localhost:18443/")
	check("不装 CA（用系统根）", nil, "https://localhost:18443/")
	check("装了 CA 但域名不对", &tls.Config{RootCAs: pool, ServerName: "wrong.example.com"}, "https://127.0.0.1:18443/")
}

func main() {
	mode := flag.String("mode", "envelope", "envelope|wrong-kek|kdf|tls")
	size := flag.Int("size", 1024, "每条数据字节数（仅 envelope 模式）")
	certs := flag.String("certs", "certs", "证书目录（仅 tls 模式）")
	flag.Parse()

	switch *mode {
	case "envelope":
		envelope(*size)
	case "wrong-kek":
		wrongKEK()
	case "kdf":
		kdf()
	case "tls":
		tlsDemo(*certs)
	default:
		fmt.Fprintf(os.Stderr, "未知模式：%s\n", *mode)
		os.Exit(1)
	}
}
