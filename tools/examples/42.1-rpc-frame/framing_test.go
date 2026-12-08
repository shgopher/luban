package main

import (
	"bytes"
	"encoding/binary"
	"testing"
)

// 用 2 字节长度前缀发一条 70,000 字节的消息，读端会读到什么。
func TestTwoByteLengthPrefixTruncates(t *testing.T) {
	body := bytes.Repeat([]byte("x"), 70_000)

	var buf bytes.Buffer
	var hdr [2]byte
	binary.BigEndian.PutUint16(hdr[:], uint16(len(body))) // 溢出点就在这里
	buf.Write(hdr[:])
	buf.Write(body)

	got := int(binary.BigEndian.Uint16(buf.Bytes()[:2]))
	t.Logf("写入消息体 %d 字节，2 字节前缀写进去的是 %d", len(body), got)

	var frameBody = make([]byte, got)
	copy(frameBody, buf.Bytes()[2:])
	t.Logf("读端按前缀只读 %d 字节，缓冲区还剩 %d 字节", got, buf.Len()-2-got)
	t.Logf("剩下的字节会被当成下一帧的长度前缀 → 整条连接的消息边界从此错位")

	var h4 [4]byte
	binary.BigEndian.PutUint32(h4[:], uint32(len(body)))
	t.Logf("换成 4 字节前缀：写 %d，读回 %d", len(body), binary.BigEndian.Uint32(h4[:]))

	if got == len(body) {
		t.Fatal("本应发生截断")
	}
}
