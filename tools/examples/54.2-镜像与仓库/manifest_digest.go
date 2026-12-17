package main

// 原理版：证明「digest 就是清单字节的 sha256」，不依赖云账号。
// 前置：本地 registry:2.8.3 在 127.0.0.1:5000，且已推送 demo/alpine:3.20。
import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"os"
)

const base = "http://127.0.0.1:5000/v2/demo/alpine/manifests/"

func fetch(ref string) ([]byte, string) {
	req, _ := http.NewRequest("GET", base+ref, nil)
	req.Header.Set("Accept", "application/vnd.oci.image.manifest.v1+json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		panic(err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != 200 {
		panic(fmt.Sprintf("HTTP %d: %s", resp.StatusCode, body))
	}
	return body, resp.Header.Get("Docker-Content-Digest")
}

func sha(b []byte) string {
	sum := sha256.Sum256(b)
	return "sha256:" + hex.EncodeToString(sum[:])
}

func verdict(ok bool) string {
	if ok {
		return "OK"
	}
	return "MISMATCH"
}

func main() {
	body, want := fetch("3.20")
	got := sha(body)
	fmt.Printf("header  =%s\ncomputed=%s %s\n", want, got, verdict(want == got))
	if want != got {
		os.Exit(1)
	}
	tampered := append(append([]byte{}, body...), '\n')
	fmt.Printf("tampered=%s %s（预期不等）\n", sha(tampered), verdict(want == sha(tampered)))
}
