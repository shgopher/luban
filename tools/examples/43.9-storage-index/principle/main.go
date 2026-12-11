// 43.9 原理版：一条只追加的日志 + 两套索引（稀疏 / 稠密）
//
// 跑法：go run ./principle
//
// 做三件事：
//  1. 往真实文件里顺序追加 2 万条变长记录（每条前面 4 字节长度），得到一份“只追加日志”
//  2. 同时生成两套索引文件：稀疏（每 4 KiB 一条，8 字节）与稠密（每条一条，20 字节）
//  3. 对 20 万个随机 offset 各查一次，分别统计“读了日志多少字节”和“耗时”
package main

import (
	"encoding/binary"
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"sort"
	"time"
)

const (
	nMsgs    = 20_000 // 消息条数
	interval = 4096   // 稀疏索引间隔：日志每攒够 4 KiB 记一条索引（Kafka 默认 log.index.interval.bytes）
	lookups  = 200_000
	base     = 0 // 段起始 offset；真实 Kafka 把它编在文件名里
)

// 稀疏索引项 8 字节 = 4 字节相对 offset + 4 字节物理位置，与 Kafka .index 同形
type sparseEntry struct {
	relOffset uint32
	position  uint32
}

func main() {
	dir, err := os.MkdirTemp("", "43.9-principle-")
	must(err)
	defer os.RemoveAll(dir)

	logPath := filepath.Join(dir, "00000000000000000000.log")
	sparsePath := filepath.Join(dir, "00000000000000000000.index")
	densePath := filepath.Join(dir, "00000000000000000000.dense")

	sparse, logBytes, denseBytes := build(logPath, sparsePath, densePath)

	fmt.Printf("日志 %d 字节（%d 条，平均 %d B/条）\n", logBytes, nMsgs, logBytes/nMsgs)
	fmt.Printf("稀疏索引 %d 项 × 8 B = %d B（每 %d B 日志一条；日志/索引 = %.0f 倍）\n",
		len(sparse), len(sparse)*8, interval, float64(logBytes)/float64(len(sparse)*8))
	fmt.Printf("稠密索引 %d 项 × 20 B = %d B（每条消息一条；日志/索引 = %.1f 倍）\n",
		nMsgs, denseBytes, float64(logBytes)/float64(denseBytes))
	fmt.Printf("同一份日志，稠密索引比稀疏索引大 %.0f 倍\n\n", float64(denseBytes)/float64(len(sparse)*8))

	logFile, err := os.Open(logPath)
	must(err)
	defer logFile.Close()
	denseFile, err := os.Open(densePath)
	must(err)
	defer denseFile.Close()

	r := rand.New(rand.NewSource(42))
	targets := make([]uint32, lookups)
	for i := range targets {
		targets[i] = uint32(r.Intn(nMsgs))
	}

	// 稀疏查：二分索引 → 从索引项的物理位置往后顺序扫，直到 offset 命中
	var scannedBytes, scannedRecords int64
	sparseMiss := 0
	start := time.Now()
	for _, t := range targets {
		b, n, ok := lookupSparse(logFile, sparse, t)
		scannedBytes += b
		scannedRecords += int64(n)
		if !ok {
			sparseMiss++
			if sparseMiss < 4 { fmt.Printf("DEBUG miss target=%d scanned=%d recs=%d\n", t, b, n) }
		}
	}
	sparseDur := time.Since(start)

	// 稠密查：第 N 条的位置 = N × 20，直接定位，不扫
	denseMiss := 0
	var denseBytesRead int64
	start = time.Now()
	for _, t := range targets {
		b, ok := lookupDense(logFile, denseFile, t)
		denseBytesRead += b
		if !ok {
			denseMiss++
		}
	}
	denseDur := time.Since(start)

	fmt.Printf("%d 次随机查找（页缓存已热，不含磁盘寻道）：\n", lookups)
	fmt.Printf("  稀疏+顺序扫   %6.0f ns/次   平均读日志 %4.0f 字节 / %4.1f 条   未命中 %d\n",
		float64(sparseDur.Nanoseconds())/lookups, float64(scannedBytes)/lookups,
		float64(scannedRecords)/lookups, sparseMiss)
	fmt.Printf("  稠密直接定位   %6.0f ns/次   平均读日志 %4.0f 字节 /  1.0 条   未命中 %d\n",
		float64(denseDur.Nanoseconds())/lookups, float64(denseBytesRead)/lookups, denseMiss)
}

// build 顺序追加日志，并同步写出两套索引；返回稀疏索引、日志字节数、稠密索引字节数
func build(logPath, sparsePath, densePath string) ([]sparseEntry, int64, int64) {
	logFile, err := os.Create(logPath)
	must(err)
	sparseFile, err := os.Create(sparsePath)
	must(err)
	denseFile, err := os.Create(densePath)
	must(err)

	// 段起点必须先占一条：第 0 条消息之前的 offset 没有任何索引项可指（Kafka 找不到时也退回 baseOffset/位置 0）
	sparse := []sparseEntry{{relOffset: base, position: 0}}
	var pos, since, denseBytes int64
	var lenBuf [4]byte
	var sBuf [8]byte
	var dBuf [20]byte

	for i := 0; i < nMsgs; i++ {
		body := make([]byte, 150+i%100) // 变长：150–249 字节，让 offset 与物理位置不是简单倍数
		for j := range body {
			body[j] = byte('a' + i%26)
		}

		// 先判断再累加，顺序与 Kafka LogSegment.append 一致
		if since > interval {
			s := sparseEntry{relOffset: uint32(base) + uint32(i), position: uint32(pos)}
			sparse = append(sparse, s)
			binary.BigEndian.PutUint32(sBuf[0:4], s.relOffset)
			binary.BigEndian.PutUint32(sBuf[4:8], s.position)
			_, err := sparseFile.Write(sBuf[:])
			must(err)
			since = 0
		}

		binary.BigEndian.PutUint32(lenBuf[:], uint32(len(body)))
		rec := make([]byte, 4+len(body))
		copy(rec, lenBuf[:])
		copy(rec[4:], body)
		n, err := logFile.Write(rec)
		must(err)
		if int64(n) != int64(len(rec)) {
			panic("短写")
		}

		// 稠密索引 20 字节 = 8 字节物理偏移 + 4 字节消息长度 + 8 字节 tag hash（这里 tag 记 0）
		binary.BigEndian.PutUint64(dBuf[0:8], uint64(pos))
		binary.BigEndian.PutUint32(dBuf[8:12], uint32(len(body)))
		binary.BigEndian.PutUint64(dBuf[12:20], 0)
		_, err = denseFile.Write(dBuf[:])
		must(err)
		denseBytes += 20

		since += int64(len(rec))
		pos += int64(len(rec))
	}

	must(logFile.Close())
	must(sparseFile.Close())
	must(denseFile.Close())
	return sparse, pos, denseBytes
}

// lookupSparse 二分找到不大于目标的最近索引项，再从它的物理位置顺序往后扫
func lookupSparse(f *os.File, sparse []sparseEntry, target uint32) (scanned int64, records int, ok bool) {
	i := sort.Search(len(sparse), func(k int) bool { return sparse[k].relOffset > target }) - 1
	if i < 0 {
		i = 0
	}
	pos := int64(sparse[i].position)
	off := sparse[i].relOffset
	buf := make([]byte, 256)

	for {
		var hdr [4]byte
		if _, err := f.ReadAt(hdr[:], pos); err != nil {
			return scanned, records, false
		}
		bodyLen := int64(binary.BigEndian.Uint32(hdr[:]))
		if _, err := f.ReadAt(buf[:bodyLen], pos+4); err != nil {
			return scanned, records, false
		}
		scanned += 4 + bodyLen
		records++
		if off == target {
			return scanned, records, true
		}
		if off > target {
			return scanned, records, false
		}
		pos += 4 + bodyLen
		off++
	}
}

// lookupDense 第 N 条消息的索引位置就是 N × 20，算出来直接读，一次定位
func lookupDense(logFile, denseFile *os.File, target uint32) (bytesRead int64, ok bool) {
	var e [20]byte
	if _, err := denseFile.ReadAt(e[:], int64(target-base)*20); err != nil {
		return 0, false
	}
	pos := int64(binary.BigEndian.Uint64(e[0:8]))
	bodyLen := int64(binary.BigEndian.Uint32(e[8:12]))
	var hdr [4]byte
	if _, err := logFile.ReadAt(hdr[:], pos); err != nil {
		return 0, false
	}
	return 4 + bodyLen, int64(binary.BigEndian.Uint32(hdr[:])) == bodyLen
}

func must(err error) {
	if err != nil {
		panic(err)
	}
}
