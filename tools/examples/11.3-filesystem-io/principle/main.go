// 教学模型：把「写缓存 / 何时刷盘」和「等就绪的四种方式」算成整数账。
// 不碰真实设备；所有数字由下面的常量推出，跨机器逐字一致。
package main

import "fmt"

const records = 12
const recordBytes = 4096
const batch = 5

func batches(n, size int) int {
	return (n + size - 1) / size // 最后不足一批也要刷一次
}

func main() {
	total := records * recordBytes
	fmt.Printf("[write] records=%d record=%dB total=%dB\n", records, recordBytes, total)
	fmt.Printf("[write] buffered: write=%d fsync=%d batch=%d\n", records, batches(records, batch), batch)
	fmt.Printf("[write] per-record-sync: write=%d fsync=%d\n", records, records)
	fmt.Printf("[write] merge: %d pages -> %d requests of %d pages\n",
		records, batches(records, 4), 4)

	const conns = 1000
	fmt.Printf("[wait] conns=%d\n", conns)
	fmt.Printf("[wait] blocking: workers=%d wait-calls=%d\n", conns, conns)
	fmt.Printf("[wait] nonblocking: workers=1 poll-calls=%d\n", conns)
	fmt.Printf("[wait] multiplex: workers=1 wait-calls=1 ready=%d\n", conns)
}
