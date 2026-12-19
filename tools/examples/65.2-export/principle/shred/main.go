// 原理版：envelope encryption + crypto-shredding（纯标准库，go run ./shred）。
package main

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
)

func mustGCM(key []byte) cipher.AEAD {
	b, _ := aes.NewCipher(key)
	g, _ := cipher.NewGCM(b)
	return g
}

func seal(g cipher.AEAD, plain, aad []byte) []byte {
	nonce := make([]byte, g.NonceSize())
	rand.Read(nonce)
	return g.Seal(nonce, nonce, plain, aad) // nonce(12B) || 密文 || tag(16B)
}

func open(g cipher.AEAD, blob, aad []byte) ([]byte, error) {
	n := g.NonceSize()
	return g.Open(nil, blob[:n], blob[n:], aad)
}

func main() {
	kek, dek1, dek2 := make([]byte, 32), make([]byte, 32), make([]byte, 32)
	rand.Read(kek)
	rand.Read(dek1)
	rand.Read(dek2)
	kekGCM := mustGCM(kek)
	wrapped1 := seal(kekGCM, dek1, []byte("dek/t-001")) // KEK 只包裹 DEK，不直接加密业务数据
	wrapped2 := seal(kekGCM, dek2, []byte("dek/t-002"))
	aad := func(t string) []byte { return []byte(t + "|records.email") }
	ct1 := seal(mustGCM(dek1), []byte("alice@a.example"), aad("t-001"))
	ct2 := seal(mustGCM(dek2), []byte("carol@b.example"), aad("t-002"))
	backup2 := append([]byte(nil), ct2...) // 备份里的密文副本
	for i := range dek2 {
		dek2[i] = 0 // ① 清零内存中的 DEK
	}
	wrapped2 = nil // ② 删除被 KEK 包裹的记录；密文原地不动
	fp := sha256.Sum256(dek1)
	_, err := open(mustGCM(dek2), backup2, aad("t-002"))
	fmt.Printf("shred 后读 t-002（含备份副本）：%v\n", err)
	d1, _ := open(kekGCM, wrapped1, []byte("dek/t-001")) // 重新解包 t-001 的 DEK
	mail, err := open(mustGCM(d1), ct1, aad("t-001"))
	fmt.Printf("t-001 DEK 指纹=%s 照常解密：%s err=%v（t-002 包裹记录已删=%v）\n", hex.EncodeToString(fp[:4]), mail, err, wrapped2 == nil)
}
