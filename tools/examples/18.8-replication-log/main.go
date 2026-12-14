package main

import "fmt"

type change struct {
	lsn   int
	key   string
	value string
}

// replay 把日志里 (from, to] 这段重放到 dst，返回新的已应用位点。
func replay(dst map[string]string, log []change, from, to int) int {
	for _, c := range log {
		if c.lsn > from && c.lsn <= to {
			dst[c.key] = c.value
			from = c.lsn
		}
	}
	return from
}

func val(m map[string]string, key string) string {
	if v, ok := m[key]; ok {
		return v
	}
	return "(空)"
}

func main() {
	log := []change{{1, "42", "NEW"}, {2, "42", "PAID"}, {3, "43", "NEW"}}
	primary, standby := map[string]string{}, map[string]string{}
	applied := 0

	for _, c := range log {
		primary[c.key] = c.value
		// 半同步：LSN=3 这次备库 1 秒没确认，主库退化为异步继续提交。
		if c.lsn == 3 {
			fmt.Println("LSN=3 等待备库确认 1s 超时 -> 退化为异步，主库照常提交")
		} else {
			applied = replay(standby, log, applied, c.lsn)
		}
		fmt.Printf("提交后：LSN=%d key=%s 主库=%s 备库已重放到=%d\n", c.lsn, c.key, primary[c.key], applied)
	}

	fmt.Printf("切主到备库：42=%s 43=%s\n", val(standby, "42"), val(standby, "43"))
	applied = replay(standby, log, applied, 3)
	fmt.Printf("从主库日志补 LSN=3 后：42=%s 43=%s 已重放到=%d\n",
		val(standby, "42"), val(standby, "43"), applied)
}
