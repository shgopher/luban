package main

import (
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
)

const recSize = 16 // 用 16 字节槽位模拟一个记录槽；真实 InnoDB 是 16KB 页

func main() {
	dir, _ := os.MkdirTemp("", "ibd-")
	defer os.RemoveAll(dir)
	path := filepath.Join(dir, "t.ibd")

	data := make([]byte, recSize*8)
	for i := 0; i < 8; i++ {
		binary.LittleEndian.PutUint32(data[i*recSize:], uint32(i+1))
	}
	os.WriteFile(path, data, 0644)
	st, _ := os.Stat(path)
	fmt.Printf("初始：8 条，文件 %d 字节\n", st.Size())

	// DELETE 只把槽位清零，文件长度不变；这就是页内空洞的最小模型
	for i := 1; i <= 8; i += 2 {
		clear(data[(i-1)*recSize : i*recSize])
	}
	os.WriteFile(path, data, 0644)
	st, _ = os.Stat(path)
	fmt.Printf("DELETE 偶数 id 后：4 条有效，文件 %d 字节\n", st.Size())

	// REBUILD 用一个新文件顺序写回有效记录，长度才会缩短
	kept := make([]byte, 0, recSize*4)
	for i := 0; i < 8; i++ {
		if binary.LittleEndian.Uint32(data[i*recSize:]) != 0 {
			kept = append(kept, data[i*recSize:(i+1)*recSize]...)
		}
	}
	os.WriteFile(path, kept, 0644)
	st, _ = os.Stat(path)
	fmt.Printf("REBUILD 后：4 条有效，文件 %d 字节\n", st.Size())
}
