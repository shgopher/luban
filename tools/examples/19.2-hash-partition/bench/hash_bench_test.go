// 19.2 哈希分区 · 哈希函数基准
// 16 字节 key，go test -bench=. -benchmem，真实机器实测，不写死数字。
package bench

import (
	"crypto/md5"
	"crypto/sha1"
	"fmt"
	"hash/crc32"
	"hash/fnv"
	"hash/maphash"
	"testing"
)

var key = []byte("user:10000000000001") // 19 字节，接近正文的「16 字节量级」

func BenchmarkCRC32(b *testing.B) {
	for i := 0; i < b.N; i++ {
		_ = crc32.ChecksumIEEE(key)
	}
}

func BenchmarkFNV1a(b *testing.B) {
	for i := 0; i < b.N; i++ {
		h := fnv.New32a()
		_, _ = h.Write(key)
		_ = h.Sum32()
	}
}

func BenchmarkMapHash(b *testing.B) {
	seed := maphash.MakeSeed()
	for i := 0; i < b.N; i++ {
		_ = maphash.Bytes(seed, key)
	}
}

func BenchmarkSHA1(b *testing.B) {
	for i := 0; i < b.N; i++ {
		_ = sha1.Sum(key)
	}
}

func BenchmarkMD5(b *testing.B) {
	for i := 0; i < b.N; i++ {
		_ = md5.Sum(key)
	}
}

func BenchmarkFmtSprintf(b *testing.B) {
	for i := 0; i < b.N; i++ {
		_ = fmt.Sprintf("user:%d", 10000000000001)
	}
}
