// 生产层的最小观察程序：环境变量只读一次，挂载文件每轮重读。
// 用它对照 Kubernetes 里「env 注入不热更、普通 ConfigMap 卷会同步」两条路径。
package main

import (
	"fmt"
	"os"
	"strings"
	"time"
)

func fileValue(path, key string) string {
	b, err := os.ReadFile(path)
	if err != nil {
		return "ERR:" + err.Error()
	}
	for _, line := range strings.Split(string(b), "\n") {
		k, v, ok := strings.Cut(strings.TrimSpace(line), "=")
		if ok && k == key {
			return v
		}
	}
	return "MISSING"
}

func main() {
	path := "/work/config/application.yaml"
	if len(os.Args) > 1 {
		path = os.Args[1]
	}
	// 只在启动时读一次：模拟进程环境变量快照。
	envPool := os.Getenv("APP_DB_POOL")
	for i := 1; i <= 5; i++ {
		fmt.Printf("tick=%d env.db.pool=%s file.db.pool=%s\n",
			i, envPool, fileValue(path, "db.pool"))
		time.Sleep(300 * time.Millisecond)
	}
}
