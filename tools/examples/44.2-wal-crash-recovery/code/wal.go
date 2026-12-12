// wal.go —— WAL 原理演示：先写日志+fsync，再改数据；崩溃后重放已提交前缀。
// 用法：
//   go run wal.go write <n>   # 写 n 条完整记录(每条 fsync)，再写半条后 SIGKILL 自杀
//   go run wal.go recover     # 从头重放，遇到半条/坏校验就停，打印恢复条数
package main

import (
	"encoding/binary"
	"fmt"
	"hash/crc32"
	"os"
	"strconv"
	"syscall"
)

const logFile = "wal.log"

// 一条记录 = [4 字节长度][payload][4 字节 crc32]
func writeRecord(f *os.File, payload []byte) {
	var lenBuf [4]byte
	binary.LittleEndian.PutUint32(lenBuf[:], uint32(len(payload)))
	f.Write(lenBuf[:])
	f.Write(payload)
	var sumBuf [4]byte
	binary.LittleEndian.PutUint32(sumBuf[:], crc32.ChecksumIEEE(payload))
	f.Write(sumBuf[:])
}

func write(n int) {
	f, _ := os.OpenFile(logFile, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0644)
	for i := 1; i <= n; i++ {
		payload := []byte(fmt.Sprintf("SET k%d=%d", i, i*10))
		writeRecord(f, payload)
		f.Sync() // 提交点：日志真正落盘
		fmt.Printf("committed: %s\n", payload)
	}
	// 模拟崩溃：写了半条、还没 fsync，进程就被 SIGKILL 杀掉
	half := []byte("SET k999=999")
	f.Write(half[:5])
	fmt.Println("crash: wrote half record, no fsync")
	syscall.Kill(syscall.Getpid(), syscall.SIGKILL)
}

func recover() {
	data, _ := os.ReadFile(logFile)
	count := 0
	for len(data) >= 4 {
		n := binary.LittleEndian.Uint32(data[:4])
		if uint32(len(data)) < 4+n+4 {
			fmt.Println("stop: incomplete record (torn tail)")
			break
		}
		payload := data[4 : 4+n]
		sum := binary.LittleEndian.Uint32(data[4+n : 8+n])
		if crc32.ChecksumIEEE(payload) != sum {
			fmt.Println("stop: checksum mismatch")
			break
		}
		fmt.Printf("replay: %s\n", payload)
		count++
		data = data[8+n:]
	}
	fmt.Printf("recovered=%d\n", count)
}

func main() {
	if len(os.Args) < 2 {
		fmt.Println("usage: wal write <n> | wal recover")
		return
	}
	switch os.Args[1] {
	case "write":
		n, _ := strconv.Atoi(os.Args[2])
		write(n)
	case "recover":
		recover()
	}
}
