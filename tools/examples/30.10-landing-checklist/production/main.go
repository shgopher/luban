package main

import (
	"bufio"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"os"
	"strconv"
	"strings"
	"time"
)

// 只实现 GET/SET 两个 RESP 命令：示例不需要引入第三方 Redis 客户端。
func redisCmd(c net.Conn, args ...string) (string, error) {
	var b strings.Builder
	fmt.Fprintf(&b, "*%d\r\n", len(args))
	for _, a := range args {
		fmt.Fprintf(&b, "$%d\r\n%s\r\n", len(a), a)
	}
	if _, err := c.Write([]byte(b.String())); err != nil {
		return "", err
	}
	br := bufio.NewReader(c)
	line, err := br.ReadString('\n')
	if err != nil {
		return "", err
	}
	line = strings.TrimRight(line, "\r\n")
	if line == "" {
		return "", errors.New("空响应")
	}
	switch line[0] {
	case '+':
		return line[1:], nil
	case '-':
		return "", errors.New(line[1:])
	case '$':
		n, err := strconv.Atoi(line[1:])
		if err != nil {
			return "", err
		}
		if n < 0 {
			return "", nil
		}
		buf := make([]byte, n+2)
		if _, err := io.ReadFull(br, buf); err != nil {
			return "", err
		}
		return string(buf[:n]), nil
	default:
		return "", fmt.Errorf("意外响应 %q", line)
	}
}

func seed(c net.Conn) error {
	good := map[string]string{
		"fleet": "order,payment,report", "people": "9", "n": "3", "s": "3",
		"infra":   "config:1,registry:1,gateway:1,trace:1,metric:1,auth:1",
		"data":    "order:1,payment:1,report:1",
		"slo":     "order:1,payment:1,report:1",
		"reasons": "order:变更,payment:隔离,report:伸缩",
	}
	bad := map[string]string{
		"fleet": "order,payment,report", "people": "9", "n": "5", "s": "4",
		"infra":   "config:1,registry:1,gateway:1,trace:0,metric:1,auth:0",
		"data":    "order:1,payment:1,report:0",
		"slo":     "order:1,payment:1,report:0",
		"reasons": "order:业务逻辑,payment:隔离,report:伸缩",
	}
	for p, m := range map[string]map[string]string{"luban3010:": good, "luban3010:bad:": bad} {
		for k, v := range m {
			if _, err := redisCmd(c, "SET", p+k, v); err != nil {
				return err
			}
		}
	}
	return nil
}

func kv(s string) map[string]string {
	m := map[string]string{}
	for _, item := range strings.Split(s, ",") {
		p := strings.SplitN(item, ":", 2)
		if len(p) == 2 {
			m[p[0]] = p[1]
		}
	}
	return m
}

func detail(bad, good, label string) string {
	if bad == "" {
		return good
	}
	return label + bad
}

func main() {
	addr := flag.String("addr", "127.0.0.1:56384", "Redis 地址")
	prefix := flag.String("prefix", "luban3010:", "键前缀")
	doSeed := flag.Bool("seed", false, "写入两份配置（好基线与坏基线）")
	dry := flag.Bool("dry-run", false, "只读：不写任何键")
	flag.Parse()

	c, err := net.DialTimeout("tcp", *addr, 2*time.Second)
	if err != nil {
		fmt.Printf("FATAL: 连不上 Redis %s：%v\n", *addr, err)
		os.Exit(1)
	}
	defer c.Close()

	if *doSeed {
		if *dry {
			fmt.Println("dry-run：只读模式，跳过 seed，不写任何键")
		} else if err := seed(c); err != nil {
			fmt.Printf("FATAL: 写配置失败：%v\n", err)
			os.Exit(2)
		} else {
			fmt.Println("seed: 已写 luban3010: 与 luban3010:bad: 两份配置（SET 幂等覆盖，不删键）")
		}
	}
	if *dry && !*doSeed {
		fmt.Println("dry-run：只读门禁，不写任何键")
	}

	keys := []string{"fleet", "people", "n", "s", "infra", "data", "slo", "reasons"}
	v := map[string]string{}
	for _, k := range keys {
		got, err := redisCmd(c, "GET", *prefix+k)
		if err != nil {
			fmt.Printf("FATAL: 读 %s%s 失败：%v\n", *prefix, k, err)
			os.Exit(2)
		}
		if got == "" {
			fmt.Printf("FATAL: %s%s 不存在——先用 -seed 写基线\n", *prefix, k)
			os.Exit(2)
		}
		v[k] = got
	}

	names := strings.Split(v["fleet"], ",")
	people, _ := strconv.Atoi(v["people"])
	n, _ := strconv.Atoi(v["n"])
	s, _ := strconv.Atoi(v["s"])
	infra, data, slo, reasons := kv(v["infra"]), kv(v["data"]), kv(v["slo"]), kv(v["reasons"])
	legal := map[string]bool{"变更": true, "隔离": true, "伸缩": true}
	missing, badData, badSLO, badReason := "", "", "", ""
	for _, k := range []string{"config", "registry", "gateway", "trace", "metric", "auth"} {
		if infra[k] != "1" {
			missing += k + " "
		}
	}
	for _, name := range names {
		if data[name] != "1" {
			badData += name + " "
		}
		if slo[name] != "1" {
			badSLO += name + " "
		}
		if !legal[reasons[name]] {
			badReason += name + "(" + reasons[name] + ") "
		}
	}

	fmt.Printf("=== 30.10 落地门禁（Redis %s / prefix=%s）===\n", *addr, *prefix)
	fmt.Printf("fleet=%s people=%d n=%d s=%d\n", v["fleet"], people, n, s)
	checks := []struct {
		name, detail string
		ok           bool
	}{
		{"团队人数", fmt.Sprintf("%d 人 / %d 服务 = %d 人每服务", people, len(names), people/len(names)), people/len(names) == 3},
		{"关键路径", fmt.Sprintf("n=%d s=%d", n, s), n <= 3 && s <= 3},
		{"拆分理由", detail(badReason, "三种合法理由齐全", "缺："), badReason == ""},
		{"七项基础设施", detail(missing, "七项齐全", "缺："), missing == ""},
		{"数据边界", detail(badData, "各服务自有数据", "共享表："), badData == ""},
		{"SLO 与值班", detail(badSLO, "都有 SLO 与值班", "缺："), badSLO == ""},
	}
	fail := 0
	for _, c := range checks {
		tag := "通过"
		if !c.ok {
			tag = "不通过"
			fail++
		}
		fmt.Printf("%-14s %-4s %s\n", c.name, tag, c.detail)
	}
	if fail > 0 {
		fmt.Printf("结论：打回，%d 项未过；修好后重跑，别拆下一个服务\n", fail)
		os.Exit(2)
	}
	fmt.Println("结论：通过，可以拆第一个服务")
}
