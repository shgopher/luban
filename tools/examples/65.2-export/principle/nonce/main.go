// 原理版：同一 DEK 复用 nonce 会泄露明文异或（纯标准库，go run ./nonce）。
package main

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"fmt"
)

func xor(a, b []byte) []byte {
	out := make([]byte, len(a))
	for i := range a {
		out[i] = a[i] ^ b[i]
	}
	return out
}

func main() {
	b, _ := aes.NewCipher(make([]byte, 32))
	g, _ := cipher.NewGCM(b)
	nonce := make([]byte, 12) // 写死同一个 nonce，模拟计数器失误
	p1, p2 := []byte("amount=100"), []byte("amount=999")
	c1, c2 := g.Seal(nil, nonce, p1, nil), g.Seal(nil, nonce, p2, nil)
	x1, x2 := xor(c1[:len(c1)-16], c2[:len(c2)-16]), xor(p1, p2)
	fmt.Printf("C1 xor C2 = %x\nP1 xor P2 = %x\n两者相等 = %v（GCM 不报错）\n", x1, x2, bytes.Equal(x1, x2))
}
