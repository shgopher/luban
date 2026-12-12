package main

// 原理版：同一份明文走 ECB 与 GCM，看重复块、篡改反应、nonce 重用；
// 再用 P-256 签名看「私钥签、公钥验」的非对称分工。
// 密钥写死只为复现，真实系统绝不这么干。

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
)

var key = []byte("0123456789abcdef0123456789abcdef") // 32 字节 = AES-256 演示密钥

func ecbEncrypt(block cipher.Block, plain []byte) []byte {
	out := make([]byte, len(plain))
	for i := 0; i < len(plain); i += aes.BlockSize {
		block.Encrypt(out[i:i+aes.BlockSize], plain[i:i+aes.BlockSize])
	}
	return out
}

func ecbDecrypt(block cipher.Block, ct []byte) []byte {
	out := make([]byte, len(ct))
	for i := 0; i < len(ct); i += aes.BlockSize {
		block.Decrypt(out[i:i+aes.BlockSize], ct[i:i+aes.BlockSize])
	}
	return out
}

func gcmSeal(block cipher.Block, nonce, plain []byte) []byte {
	gcm, _ := cipher.NewGCM(block)
	return gcm.Seal(append([]byte{}, nonce...), nonce, plain, nil)
}

func gcmOpen(block cipher.Block, sealed []byte) ([]byte, error) {
	gcm, _ := cipher.NewGCM(block)
	n := gcm.NonceSize()
	return gcm.Open(nil, sealed[:n], sealed[n:], nil)
}

// repeatBlocks 数 16 字节块里出现过几次「和前面的块相同」，第一块不计。
func repeatBlocks(b []byte) int {
	seen := map[string]bool{}
	dup := 0
	for i := 0; i+16 <= len(b); i += 16 {
		cur := string(b[i : i+16])
		if seen[cur] {
			dup++
		}
		seen[cur] = true
	}
	return dup
}

func xor(a, b []byte) []byte {
	out := make([]byte, len(a))
	for i := range a {
		out[i] = a[i] ^ b[i]
	}
	return out
}

func main() {
	block, _ := aes.NewCipher(key)
	plain := bytes.Repeat([]byte("SALARY=100000;  "), 8) // 128 字节 = 8 个 16 字节块

	ecb := ecbEncrypt(block, plain)
	nonce1 := make([]byte, 12)
	nonce2 := make([]byte, 12)
	_, _ = rand.Read(nonce1)
	_, _ = rand.Read(nonce2)
	g1 := gcmSeal(block, nonce1, plain)
	g2 := gcmSeal(block, nonce2, plain)

	fmt.Printf("明文 %d 字节 = 8 个 16 字节块\n", len(plain))
	fmt.Printf("ECB 重复块 %d/8；GCM 重复块（不含 nonce 和标签）%d/8\n",
		repeatBlocks(ecb), repeatBlocks(g1[12:len(g1)-16]))
	fmt.Printf("同一明文加密两次：ECB 密文相同=%v，GCM 密文相同=%v\n",
		bytes.Equal(ecb, ecbEncrypt(block, plain)), bytes.Equal(g1, g2))
	fmt.Printf("密文长度：ECB=%d，GCM=%d（GCM 另带 12 字节 nonce 与 16 字节标签）\n\n",
		len(ecb), len(g1))

	badGCM := append([]byte{}, g1...)
	badGCM[len(badGCM)-1] ^= 0x01
	_, err := gcmOpen(block, badGCM)
	fmt.Printf("GCM 密文改 1 字节 -> 解密报错：%v\n", err)

	badECB := append([]byte{}, ecb...)
	badECB[0] ^= 0x01
	fmt.Printf("ECB 密文改 1 字节 -> 解密成功，第 1 块变成 %q（其余 7 块不变）\n\n",
		string(ecbDecrypt(block, badECB)[:16]))

	// GCM 内部是 CTR：nonce 重用会让两段密文的异或等于两段明文的异或。
	fixedNonce := make([]byte, 12)
	p1 := []byte("SALARY=100000;  ")
	p2 := []byte("SALARY=200000;  ")
	c1 := gcmSeal(block, fixedNonce, p1)
	c2 := gcmSeal(block, fixedNonce, p2)
	fmt.Printf("nonce 重用：两次都加密成功，Go 不报错\n")
	fmt.Printf("C1⊕C2 = %s\n", hex.EncodeToString(xor(c1[12:28], c2[12:28])))
	fmt.Printf("P1⊕P2 = %s，两者相同=%v\n\n",
		hex.EncodeToString(xor(p1, p2)), bytes.Equal(xor(c1[12:28], c2[12:28]), xor(p1, p2)))

	// 非对称：私钥签名、公钥验签，不用来搬大块数据。
	priv, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	digest := sha256.Sum256(plain)
	sig, _ := ecdsa.SignASN1(rand.Reader, priv, digest[:])
	badSig := append([]byte{}, sig...)
	badSig[10] ^= 0x01
	fmt.Printf("P-256 签名 %d 字节，公钥验真签=%v，改 1 字节后验签=%v\n",
		len(sig), ecdsa.VerifyASN1(&priv.PublicKey, digest[:], sig),
		ecdsa.VerifyASN1(&priv.PublicKey, digest[:], badSig))
}
