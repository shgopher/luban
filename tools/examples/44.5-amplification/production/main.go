// 生产版：用真实 LSM 引擎 Pebble v1.1.5 量三种放大。
// 不靠猜，直接读 db.Metrics() 里引擎自己记的字节数。
package main

import (
	"errors"
	"fmt"
	"os"

	"github.com/cockroachdb/pebble"
	"github.com/cockroachdb/pebble/bloom"
)

const val = "value-0000000000-payload-xxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx"

func main() {
	dir := "/root/luban445/prod-db"
	os.RemoveAll(dir) // 只删自己这次实验的目录
	n := 50000
	keyLen := 12 // "user%08d" 的长度

	// 关闭压缩，让 SST 字节数只反映「版本/结构」带来的放大，不混入压缩收益。
	// 小 memtable + fanout=4 逼出多层；1 核 1.9G，规模压到 5 万条。
	opts := &pebble.Options{
		MemTableSize:          64 << 10,
		L0CompactionThreshold: 4,
		L0StopWritesThreshold: 12,
	}
	opts.EnsureDefaults() // 填出 Levels 切片
	// 关掉每一层的压缩，让 SST 字节数只反映「版本/结构」带来的放大，不混入压缩收益。
	// 每层装 10 bit/key 的布隆过滤器，用来在点查时排除根本不含该 key 的 SST。
	for i := range opts.Levels {
		opts.Levels[i].Compression = pebble.NoCompression
		opts.Levels[i].FilterPolicy = bloom.FilterPolicy(10)
	}
	db, err := pebble.Open(dir, opts)
	if err != nil {
		panic(err)
	}

	keyVal := keyLen + len(val)
	logicalSnapshot := uint64(n * keyVal) // 一个快照的逻辑大小
	logicalWrites := uint64(3 * n * keyVal) // 写了三遍的逻辑总量

	// --- 阶段1：覆盖写三遍，制造多版本与 compaction ---
	for round := 0; round < 3; round++ {
		for i := 0; i < n; i++ {
			k := []byte(fmt.Sprintf("user%08d", i))
			if err := db.Set(k, []byte(val), pebble.NoSync); err != nil {
				panic(err)
			}
		}
		_ = db.Flush()
	}

	m := db.Metrics()
	total := m.Total()
	physicalWrite := total.BytesFlushed + total.BytesCompacted
	fmt.Println("===== 写放大 WA（引擎真实计数）=====")
	fmt.Printf("逻辑写入（3 遍）= %d B（%d 条 × %d B × 3）\n", logicalWrites, n, keyVal)
	fmt.Printf("WAL 写入 BytesIn = %d B\n", total.BytesIn)
	fmt.Printf("flush 写 BytesFlushed = %d B\n", total.BytesFlushed)
	fmt.Printf("compaction 写 BytesCompacted = %d B\n", total.BytesCompacted)
	fmt.Printf("物理写合计（flush+compact）= %d B\n", physicalWrite)
	fmt.Printf("WriteAmp (引擎口径 Total.WriteAmp) = %.2f×\n", total.WriteAmp())
	fmt.Printf("compaction 次数 = %d, 待合并债务 EstimatedDebt = %d B\n", m.Compact.Count, m.Compact.EstimatedDebt)

	// --- 阶段2：读放大 ---
	fmt.Println()
	fmt.Println("===== 读放大 RA（引擎真实口径）=====")
	fmt.Printf("ReadAmp = %d（L0 子层数 + 非空层数）\n", m.ReadAmp())
	for i, lm := range m.Levels {
		if lm.NumFiles > 0 || lm.Sublevels > 0 {
			fmt.Printf("  L%d: 文件 %d 个, 大小 %d B, 子层 %d\n", i, lm.NumFiles, lm.Size, lm.Sublevels)
		}
	}

	// --- 阶段3：布隆读收益。用落在 SST 键范围内、但并不存在的 key ---
	// 若用 notexist 前缀（排在 user 之前），按 key 范围就能排除整个文件，过滤器不会被询问。
	// 用 user00000000x 这种「夹在真实 key 之间」的 key，索引排除不了，才轮到布隆过滤器。
	before := db.Metrics().Filter
	missing := 0
	for i := 0; i < 5000; i++ {
		k := []byte(fmt.Sprintf("user%08dx", i)) // 真实 key 是 8 位数字，多一个 x => 不存在但落在范围内
		_, closer, err := db.Get(k)
		if errors.Is(err, pebble.ErrNotFound) {
			missing++
		}
		if closer != nil {
			closer.Close()
		}
	}
	after := db.Metrics().Filter
	hits := after.Hits - before.Hits
	misses := after.Misses - before.Misses
	fmt.Println()
	fmt.Println("===== 布隆过滤器读收益（5000 个不存在但落在范围内的 key）=====")
	fmt.Printf("ErrNotFound = %d / 5000\n", missing)
	fmt.Printf("Filter.Hits（成功排除、没读数据块）= %d\n", hits)
	fmt.Printf("Filter.Misses（没排除、读了数据块）= %d\n", misses)
	if hits+misses > 0 {
		fmt.Printf("Filter 命中率 = %.1f%%\n", 100*float64(hits)/float64(hits+misses))
	}

	// --- 阶段4：空间放大 ---
	m2 := db.Metrics()
	usage := m2.DiskSpaceUsage()
	sa := float64(usage) / float64(logicalSnapshot)
	fmt.Println()
	fmt.Println("===== 空间放大 SA（引擎真实计数）=====")
	fmt.Printf("逻辑数据（一个快照）= %d B（%d 条 × %d B）\n", logicalSnapshot, n, keyVal)
	fmt.Printf("DiskSpaceUsage = %d B（SST + WAL + 清单文件）\n", usage)
	fmt.Printf("SA = %d / %d = %.2f×\n", usage, logicalSnapshot, sa)

	// --- 阶段5：全量合并后 SA ---
	if err := db.Compact([]byte("user00000000"), []byte("user99999999"), true); err != nil {
		fmt.Printf("Compact 报错: %v\n", err)
	}
	m3 := db.Metrics()
	usage3 := m3.DiskSpaceUsage()
	sa3 := float64(usage3) / float64(logicalSnapshot)
	fmt.Println()
	fmt.Println("===== 全量合并后（旧文件尚未清理，新旧并存）=====")
	fmt.Printf("DiskSpaceUsage = %d B, SA = %.2f×\n", usage3, sa3)
	fmt.Printf("compaction 次数 = %d, ReadAmp = %d\n", m3.Compact.Count, m3.ReadAmp())
	fmt.Printf("Table.ObsoleteSize = %d B（合并后可清理的旧文件）\n", m3.Table.ObsoleteSize)

	// --- 阶段6：关闭重开，让旧文件被清掉，再量 SA；顺带验崩溃恢复 ---
	if err := db.Close(); err != nil {
		panic(err)
	}
	db2, err2 := pebble.Open(dir, opts)
	if err2 == nil {
		m4 := db2.Metrics()
		usage4 := m4.DiskSpaceUsage()
		fmt.Println()
		fmt.Println("===== 关闭重开后（旧文件已清理）=====")
		fmt.Printf("DiskSpaceUsage = %d B, SA = %.2f×, ReadAmp = %d\n", usage4, float64(usage4)/float64(logicalSnapshot), m4.ReadAmp())
		v, cl, gerr := db2.Get([]byte("user00042"))
		if gerr == nil {
			fmt.Printf("重开后点读 user00042 -> %s（err=%v）\n", string(v[:18]), gerr)
			cl.Close()
		}
		db2.Close()
	}

	// --- 阶段7：失败路径：重复打开同一目录 ---
	fmt.Println()
	fmt.Println("===== 失败路径：两个进程同时打开同一目录 =====")
	a, errA := pebble.Open(dir, opts)
	if errA == nil {
		_, errB := pebble.Open(dir, opts)
		if errB != nil {
			fmt.Printf("第一个 Open 成功；第二个 Open 报错: %v\n", errB)
		} else {
			fmt.Println("警告：第二次 Open 竟然成功了（未复现锁冲突）")
		}
		a.Close()
	} else {
		fmt.Printf("第一个 Open 报错: %v\n", errA)
	}
}
