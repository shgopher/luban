// 原理版：不依赖任何中间件，用纯 Go 标准库演示 OTA 的四件保命事：
// 清单签名（ed25519）、固件哈希（SHA256）、断点续传拼接、A/B 试启动回滚。
package main

import (
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
)

type Manifest struct {
	Product  string `json:"product"`
	HwRev    string `json:"hw_rev"`
	Version  string `json:"version"`
	Size     int    `json:"size"`
	SHA256   string `json:"sha256"`
	URL      string `json:"url"`
	NotAfter int64  `json:"not_after"`
	Rollback string `json:"rollback_to,omitempty"`
}

func canonical(m Manifest) []byte { b, _ := json.Marshal(m); return b }

func sha(b []byte) string { s := sha256.Sum256(b); return hex.EncodeToString(s[:]) }

// 固件用固定种子生成，保证每次运行输出一致（生产里是构建产物）。
func firmware(n int) []byte {
	b := make([]byte, n)
	x := uint32(0x9e3779b9)
	for i := range b {
		x ^= x << 13
		x ^= x >> 17
		x ^= x << 5
		b[i] = byte(x)
	}
	return b
}

// A/B 分区状态：新固件只写非活动分区，旧分区从不覆盖。
type state struct {
	Active      string
	Pending     string
	Attempts    int
	Version     string
	PrevVersion string
}

func (s *state) stage(slot, ver string) {
	s.Pending, s.Attempts, s.PrevVersion, s.Version = slot, 0, s.Version, ver
}

func (s *state) bootFail(max int) string {
	s.Attempts++
	if s.Attempts >= max {
		s.Pending, s.Attempts, s.Version = "", 0, s.PrevVersion
		return "回滚"
	}
	return "继续待启动"
}

func (s *state) bootOK() {
	s.Active, s.Pending, s.Attempts = s.Pending, "", 0
}

func main() {
	fw := firmware(4096)
	// 演示用固定种子生成密钥对；生产里私钥在离线签名机，设备只存公钥。
	priv := ed25519.NewKeyFromSeed(bytes.Repeat([]byte{7}, ed25519.SeedSize))
	pub := priv.Public().(ed25519.PublicKey)
	m := Manifest{
		Product: "gw-x1", HwRev: "A", Version: "2.3.0",
		Size: len(fw), SHA256: sha(fw),
		URL:      "https://cdn.example/fw/2.3.0/fw.bin",
		NotAfter: 1893456000, Rollback: "2.2.9",
	}
	sig := ed25519.Sign(priv, canonical(m))
	fmt.Printf("固件 %d B，sha256=%s\n", len(fw), m.SHA256)

	// 1. 验签：清单被改任何一个字段都要失败
	fmt.Println("验签(原清单):", ed25519.Verify(pub, canonical(m), sig))
	bad := m
	bad.Version = "2.4.0"
	fmt.Println("验签(改 version):", ed25519.Verify(pub, canonical(bad), sig))

	// 2. 校验固件：改 1 个字节，SHA256 不匹配
	tampered := append([]byte(nil), fw...)
	tampered[100] ^= 0xff
	fmt.Printf("篡改固件: 期望 %s… 实际 %s… 一致=%v\n", m.SHA256[:8], sha(tampered)[:8], sha(tampered) == m.SHA256)

	// 3. 断点续传：前 1024 B + 后 3072 B 拼起来与整包一致
	joined := append(append([]byte(nil), fw[:1024]...), fw[1024:]...)
	fmt.Printf("续传拼接: 1024+%d=%d 哈希一致=%v\n", len(fw)-1024, len(joined), sha(joined) == m.SHA256)

	// 4. A/B 状态机：连续两次启动失败回滚；一次成功即提交
	st := state{Active: "A", Version: "2.2.9"}
	st.stage("B", "2.3.0")
	fmt.Printf("Stage(B, 2.3.0): active=%s pending=%s attempts=%d\n", st.Active, st.Pending, st.Attempts)
	fmt.Printf("第 1 次启动失败: %s attempts=%d version=%s\n", st.bootFail(2), st.Attempts, st.Version)
	fmt.Printf("第 2 次启动失败: %s active=%s pending=%q version=%s\n", st.bootFail(2), st.Active, st.Pending, st.Version)
	st.stage("B", "2.3.0")
	st.bootOK()
	fmt.Printf("再次升级并启动成功: active=%s version=%s\n", st.Active, st.Version)
}
