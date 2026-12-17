// 配置合并器：默认值 < 文件 < 环境变量 < 启动参数。
// 每个值记住来源；启动时校验类型、必填项与未知 key；打印前脱敏。
package main

import (
	"fmt"
	"os"
	"sort"
	"strconv"
	"strings"
)

type cfg struct {
	val map[string]string
	src map[string]string
}

func newCfg() *cfg { return &cfg{map[string]string{}, map[string]string{}} }

func (c *cfg) merge(name string, m map[string]string) {
	for k, v := range m {
		c.val[k], c.src[k] = v, name
	}
}

// APP_DB_POOL=80 -> db.pool=80；APP_FEATURE_CHECKOUT=true -> feature.checkout=true
func envLayer(prefix string) map[string]string {
	out := map[string]string{}
	for _, kv := range os.Environ() {
		k, v, ok := strings.Cut(kv, "=")
		if !ok || !strings.HasPrefix(k, prefix) || len(k) == len(prefix) {
			continue
		}
		key := strings.ToLower(strings.ReplaceAll(strings.TrimPrefix(k, prefix), "_", "."))
		out[key] = v
	}
	return out
}

func flagLayer(args []string) map[string]string {
	out := map[string]string{}
	for _, a := range args {
		if k, v, ok := strings.Cut(strings.TrimPrefix(a, "--"), "="); ok && strings.HasPrefix(a, "--") {
			out[k] = v
		}
	}
	return out
}

// 生产里改为读真实文件；这里把文件内容写成常量，保证 anywhere 可复跑。
func fileLayer() map[string]string {
	return map[string]string{"db.host": "db.prod", "db.pool": "50"}
}

var types = map[string]string{
	"db.host": "string", "db.port": "int", "db.pool": "int",
	"db.password": "secret", "feature.checkout": "bool", "log.level": "string",
}

func main() {
	c := newCfg()
	c.merge("defaults", map[string]string{
		"log.level": "info", "db.host": "127.0.0.1", "db.port": "5432",
		"db.pool": "10", "db.password": "", "feature.checkout": "false",
	})
	c.merge("file", fileLayer())
	c.merge("env", envLayer("APP_"))
	c.merge("flags", flagLayer(os.Args[1:]))

	keys := make([]string, 0, len(c.val))
	for k := range c.val {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	fmt.Println("① 生效配置（来源 + 脱敏值）")
	fmt.Printf("%-18s %-9s %-8s %s\n", "KEY", "SOURCE", "TYPE", "VALUE")
	for _, k := range keys {
		v, t := c.val[k], types[k]
		if t == "" {
			t = "string"
		}
		if t == "secret" {
			v = "***"
		}
		fmt.Printf("%-18s %-9s %-8s %s\n", k, c.src[k], t, v)
	}

	fmt.Println("\n② 校验：类型 + 必填 + 未知 key")
	var errs []string
	for _, k := range keys {
		if _, ok := types[k]; !ok {
			errs = append(errs, fmt.Sprintf("未知 key %s（source=%s）", k, c.src[k]))
		}
	}
	for k, t := range types {
		v, ok := c.val[k]
		if !ok {
			errs = append(errs, k+" 缺失")
			continue
		}
		switch t {
		case "int":
			if _, err := strconv.Atoi(v); err != nil {
				errs = append(errs, fmt.Sprintf("%s=%q 不是整数", k, v))
			}
		case "bool":
			if _, err := strconv.ParseBool(v); err != nil {
				errs = append(errs, fmt.Sprintf("%s=%q 不是布尔值", k, v))
			}
		case "secret":
			if v == "" {
				errs = append(errs, fmt.Sprintf("%s 为空（source=%s）", k, c.src[k]))
			}
		}
	}
	if n, err := strconv.Atoi(c.val["db.pool"]); err == nil && n <= 0 {
		errs = append(errs, "db.pool 必须大于 0")
	}
	if len(errs) > 0 {
		sort.Strings(errs)
		fmt.Println("   FAIL: " + strings.Join(errs, "；"))
		fmt.Println("   启动中止：配置错误要在启动时炸，不要等到第一个请求")
		os.Exit(1)
	}
	fmt.Printf("   OK：%d 个 key，%d 个来自 env，%d 个来自 flags\n",
		len(keys), countSrc(c.src, "env"), countSrc(c.src, "flags"))
}

func countSrc(src map[string]string, name string) int {
	n := 0
	for _, s := range src {
		if s == name {
			n++
		}
	}
	return n
}
