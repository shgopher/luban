// 生产版：用真实 Redis 演示「字段台账 → 脱敏导出 → 跨副本删除 → 审计残余」闭环。
// 只用标准库手写一个最小 RESP 客户端，避免拉第三方模块；真实组件是 Redis 7-alpine。
// 用法：main.go -action seed|raw|export|erase|audit -uid u1001 [-map datamap.json]
package main

import (
	"bufio"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net"
	"os"
	"sort"
	"strings"
)

// Field 是台账一行：字段名、分类、合法性基础、脱敏模板、出现的副本（主库/缓存/搜索索引/备份/日志）。
type Field struct {
	Name   string   `json:"name"`
	Class  string   `json:"class"`
	Basis  string   `json:"basis"`
	Mask   string   `json:"mask"`
	Copies []string `json:"copies"`
}

type DataMap struct {
	Fields []Field `json:"fields"`
}

// copyKey 把副本名映射到真实 Redis 键。
func copyKey(uid, c string) string {
	m := map[string]string{
		"主库":   "main",
		"缓存":   "cache",
		"搜索索引": "idx",
		"备份":   "bak",
		"日志":   "log",
	}
	return "pi:" + uid + ":" + m[c]
}

// resp 是一个极简 Redis 协议客户端。
type resp struct {
	conn net.Conn
	r    *bufio.Reader
}

func dial(addr string) (*resp, error) {
	c, err := net.Dial("tcp", addr)
	if err != nil {
		return nil, err
	}
	return &resp{conn: c, r: bufio.NewReader(c)}, nil
}

func (c *resp) close() { c.conn.Close() }

func (c *resp) do(args ...string) (interface{}, error) {
	var b strings.Builder
	fmt.Fprintf(&b, "*%d\r\n", len(args))
	for _, a := range args {
		fmt.Fprintf(&b, "$%d\r\n%s\r\n", len(a), a)
	}
	if _, err := io.WriteString(c.conn, b.String()); err != nil {
		return nil, err
	}
	return c.read()
}

func (c *resp) read() (interface{}, error) {
	line, err := c.r.ReadString('\n')
	if err != nil {
		return nil, err
	}
	line = strings.TrimRight(line, "\r\n")
	if len(line) == 0 {
		return nil, fmt.Errorf("empty resp")
	}
	switch line[0] {
	case '+':
		return line[1:], nil
	case '-':
		return nil, fmt.Errorf("redis: %s", line[1:])
	case ':':
		var n int64
		fmt.Sscanf(line[1:], "%d", &n)
		return n, nil
	case '$':
		var n int
		fmt.Sscanf(line[1:], "%d", &n)
		if n < 0 {
			return nil, nil
		}
		buf := make([]byte, n+2)
		io.ReadFull(c.r, buf)
		return string(buf[:n]), nil
	case '*':
		var n int
		fmt.Sscanf(line[1:], "%d", &n)
		out := make([]interface{}, 0, n)
		for i := 0; i < n; i++ {
			v, err := c.read()
			if err != nil {
				return nil, err
			}
			out = append(out, v)
		}
		return out, nil
	}
	return nil, fmt.Errorf("unknown resp prefix %q", line[0])
}

func loadMap(path string) (DataMap, error) {
	var dm DataMap
	b, err := os.ReadFile(path)
	if err != nil {
		return dm, err
	}
	err = json.Unmarshal(b, &dm)
	return dm, err
}

// unionCopies 返回台账允许副本的并集（去重、稳定排序），这就是删除作业的目标清单。
func unionCopies(dm DataMap) []string {
	seen := map[string]bool{}
	for _, f := range dm.Fields {
		for _, cp := range f.Copies {
			seen[cp] = true
		}
	}
	out := make([]string, 0, len(seen))
	for k := range seen {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func main() {
	addr := flag.String("addr", "127.0.0.1:16379", "Redis 地址")
	uid := flag.String("uid", "u1001", "用户编号")
	action := flag.String("action", "seed", "seed|raw|export|erase|audit")
	mapPath := flag.String("map", "datamap.json", "字段台账 JSON")
	flag.Parse()

	dm, err := loadMap(*mapPath)
	if err != nil {
		fmt.Fprintln(os.Stderr, "loadMap error:", err)
		os.Exit(1)
	}
	c, err := dial(*addr)
	if err != nil {
		fmt.Fprintln(os.Stderr, "dial error:", err)
		os.Exit(1)
	}
	defer c.close()

	copies := unionCopies(dm)

	switch *action {
	case "seed":
		// 把一条用户记录同时写进台账声明的每个副本；真实键里存的是明文 JSON。
		for _, cp := range copies {
			val := fmt.Sprintf(`{"uid":%q,"phone":"13812345678","id_card":"110101199001011234","face":"base64:AAA","addr":"北京市海淀区中关村1号","via":%q}`, *uid, cp)
			v, err := c.do("SET", copyKey(*uid, cp), val)
			if err != nil {
				fmt.Fprintln(os.Stderr, "SET error:", err)
				os.Exit(1)
			}
			fmt.Printf("SET %-24s %v\n", copyKey(*uid, cp), v)
		}
	case "raw":
		// 明文视图：证明缓存/索引/日志里确实躺着敏感字段（泄露面）。
		for _, cp := range copies {
			v, err := c.do("GET", copyKey(*uid, cp))
			if err != nil {
				fmt.Fprintln(os.Stderr, "GET error:", err)
				os.Exit(1)
			}
			if v == nil {
				fmt.Printf("%-24s <nil>\n", copyKey(*uid, cp))
			} else {
				fmt.Printf("%-24s %v\n", copyKey(*uid, cp), v)
			}
		}
	case "export":
		// 权利响应之「访问/复制权」：从主库读原文，按台账脱敏后导出。
		v, err := c.do("GET", copyKey(*uid, "主库"))
		if err != nil {
			fmt.Fprintln(os.Stderr, "GET error:", err)
			os.Exit(1)
		}
		if v == nil {
			fmt.Fprintln(os.Stderr, "not found:", *uid)
			os.Exit(3)
		}
		var raw map[string]interface{}
		json.Unmarshal([]byte(v.(string)), &raw)
		fmt.Println("export (masked) for", *uid)
		for _, f := range dm.Fields {
			// 敏感字段若基础是单独同意而台账未放行（这里统一 mock 未放行），不出现在导出里。
			if f.Class == "敏感个人信息" && f.Basis == "单独同意" {
				fmt.Printf("  %-8s <omitted: no consent>\n", f.Name)
				continue
			}
			fmt.Printf("  %-8s %s\n", f.Name, f.Mask)
		}
	case "erase":
		// 权利响应之「删除权」：按台账并集逐副本删除，返回实际删除键数。
		n := 0
		for _, cp := range copies {
			v, err := c.do("DEL", copyKey(*uid, cp))
			if err != nil {
				fmt.Fprintln(os.Stderr, "DEL error:", err)
				os.Exit(1)
			}
			nv, _ := v.(int64)
			n += int(nv)
			fmt.Printf("DEL %-24s -> %d\n", copyKey(*uid, cp), nv)
		}
		fmt.Printf("erased keys=%d from %d copies\n", n, len(copies))
	case "audit":
		// 审计：SCAN 所有 pi:<uid>:* 键，列出残余；有残余返回码 2。
		keys := []string{}
		var cursor = "0"
		for {
			v, err := c.do("SCAN", cursor, "MATCH", "pi:"+*uid+":*", "COUNT", "100")
			if err != nil {
				fmt.Fprintln(os.Stderr, "SCAN error:", err)
				os.Exit(1)
			}
			arr := v.([]interface{})
			cursor = arr[0].(string)
			batch := arr[1].([]interface{})
			for _, k := range batch {
				keys = append(keys, k.(string))
			}
			if cursor == "0" {
				break
			}
		}
		sort.Strings(keys)
		fmt.Printf("audit %s: remaining keys=%d\n", *uid, len(keys))
		for _, k := range keys {
			fmt.Println("  RESIDUAL", k)
		}
		if len(keys) > 0 {
			os.Exit(2)
		}
	}
}
