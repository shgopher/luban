// 14.3 漂移检测原理版：期望态与实际态的规范化 diff + 分级动作。
// 只用 Go 标准库；go run . 即可复现，无需集群或配置中心。
package main

import (
	"fmt"
	"os"
	"reflect"
	"sort"
	"strings"
)

type desiredState struct {
	Replicas int
	Image    string
	Env      map[string]string
	Job      bool
	IAMRole  string
}

type actualState struct {
	Replicas       int
	Image          string
	Env            map[string]string
	Job            bool
	IAMRole        string
	CreationStamp  string // 服务端自动生成；不应算漂移
	ResourceVer    string // 服务端自动生成；不应算漂移
	Ready          int    // 运行时状态；不应算漂移
}

type diff struct {
	path           string
	desired, actual string
	level, action   string
	reason          string
}

func normalizeEnv(src map[string]string) (map[string]string, []string) {
	out := make(map[string]string)
	var dropped []string
	for k, v := range src {
		if strings.HasPrefix(k, "TRACE_") { // 服务端注入的采样字段
			dropped = append(dropped, k)
			continue
		}
		out[k] = v
	}
	sort.Strings(dropped)
	return out, dropped
}

func classify(path string) (string, string, string) {
	switch {
	case strings.HasPrefix(path, "iam.role"):
		return "P0", "告警", "不自动撤权：可能打断合法应急授权"
	case path == "job.enabled":
		return "P1", "告警", "不自动重建：可能用错版本或丢数据"
	case path == "deployment.image" || path == "deployment.replicas":
		return "P2", "告警", "不自动纠正：可能抹掉正在生效的止血修复"
	default:
		return "P3", "自动纠正", "可逆的非敏感键，恢复期望值并写审计"
	}
}

func compare(d desiredState, a actualState) ([]diff, []string) {
	cleanEnv, dropped := normalizeEnv(a.Env)
	var out []diff
	add := func(path string, want, got interface{}) {
		level, action, reason := classify(path)
		out = append(out, diff{path, fmt.Sprint(want), fmt.Sprint(got), level, action, reason})
	}
	if d.Replicas != a.Replicas {
		add("deployment.replicas", d.Replicas, a.Replicas)
	}
	if d.Image != a.Image {
		add("deployment.image", d.Image, a.Image)
	}
	if !reflect.DeepEqual(d.Env, cleanEnv) {
		for _, k := range []string{"LOG_LEVEL", "DB_POOL"} {
			if d.Env[k] != cleanEnv[k] {
				add("deployment.env."+k, d.Env[k], cleanEnv[k])
			}
		}
	}
	if d.Job != a.Job {
		add("job.enabled", d.Job, a.Job)
	}
	if d.IAMRole != a.IAMRole {
		add("iam.role", d.IAMRole, a.IAMRole)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].path < out[j].path })
	return out, dropped
}

func main() {
	want := desiredState{
		Replicas: 3, Image: "registry.internal/orders:v1.2.0",
		Env: map[string]string{"LOG_LEVEL": "info", "DB_POOL": "20"},
		Job: true, IAMRole: "orders-read",
	}
	got := actualState{
		Replicas: 5, Image: "registry.internal/orders:v1.2.1",
		Env: map[string]string{"LOG_LEVEL": "debug", "DB_POOL": "20", "TRACE_SAMPLE": "0.1"},
		Job: false, IAMRole: "orders-admin",
		CreationStamp: "2026-11-20T10:00:00Z", ResourceVer: "88421", Ready: 5,
	}
	diffs, dropped := compare(want, got)
	ignored := 3 + len(dropped) // creation_timestamp / resource_version / status.ready
	fmt.Printf("== 1. 规范化：剔除 %d 个服务端字段：creation_timestamp, resource_version, status.ready, %s\n",
		ignored, strings.Join(dropped, ", "))
	fmt.Printf("\n== 2. 差异：desired -> actual，共 %d 项 ==\n", len(diffs))
	for _, x := range diffs {
		fmt.Printf("%-24s | %-20s -> %-20s\n", x.path, x.desired, x.actual)
	}
	fmt.Println("\n== 3. 分级与动作 ==")
	alerts := 0
	for _, x := range diffs {
		if x.action == "告警" {
			alerts++
		}
		fmt.Printf("[%s][%s] %-24s %s\n", x.level, x.action, x.path, x.reason)
	}
	fmt.Printf("\n== 4. 统计 ==\n%d 项漂移：告警 %d 项，自动纠正 %d 项，忽略 %d 项\n",
		len(diffs), alerts, len(diffs)-alerts, ignored)
	if os.Getenv("STRICT") == "1" && len(diffs) > 0 {
		fmt.Println("STRICT=1：检测到漂移，按约定退出码 2 结束（go run 会显示 exit status 2，进程码 1）")
		os.Exit(2) // CI 里把「有漂移」变成非零退出码
	}
}
