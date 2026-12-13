// 生产版演示：治理平台作为「写通道」，把限流阈值写进 Consul KV，自己只存审计。
// 依赖：Go 1.24+（只用标准库）、Consul 1.20.5（docker run ... agent -dev）。
// 用法：govctl write <alice|bob|carol|guest> <svc> <limit>
//      govctl read <svc> | log | rollback <id> [--force] | down <svc>
package main

import (
	"bufio"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"
)

const auditFile = "audit.jsonl"

var owners = map[string]struct {
	role  string
	svcs  map[string]bool
}{
	"alice": {"operator", map[string]bool{"user-svc": true}},
	"bob":   {"operator", map[string]bool{"order-svc": true}},
	"carol": {"admin", nil},
}

type record struct {
	ID         int    `json:"id"`
	Who        string `json:"who"`
	Svc        string `json:"svc"`
	From       int    `json:"from"`
	To         int    `json:"to"`
	AfterIndex uint64 `json:"after_index"`
}

func addr() string {
	if v := os.Getenv("CONSUL_ADDR"); v != "" {
		return v
	}
	return "http://127.0.0.1:8500"
}

var client = &http.Client{Timeout: 2 * time.Second}

func kvURL(svc string) string { return addr() + "/v1/kv/gov/" + svc + "/limit" }

func read(svc string) (int, uint64, error) {
	resp, err := client.Get(kvURL(svc))
	if err != nil {
		return 0, 0, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(resp.Body)
		return 0, 0, fmt.Errorf("Consul 返回 %d: %s", resp.StatusCode, strings.TrimSpace(string(b)))
	}
	var meta []struct {
		Value       string `json:"Value"`
		ModifyIndex uint64 `json:"ModifyIndex"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&meta); err != nil {
		return 0, 0, err
	}
	if len(meta) == 0 {
		return 0, 0, fmt.Errorf("键不存在：gov/%s/limit", svc)
	}
	raw, err := base64.StdEncoding.DecodeString(meta[0].Value)
	if err != nil {
		return 0, 0, err
	}
	v, err := strconv.Atoi(string(raw))
	return v, meta[0].ModifyIndex, err
}

func write(svc string, value int, cas uint64) error {
	u := kvURL(svc)
	if cas > 0 {
		u += "?cas=" + strconv.FormatUint(cas, 10)
	}
	req, _ := http.NewRequest(http.MethodPut, u, strings.NewReader(strconv.Itoa(value)))
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("Consul 返回 %d: %s", resp.StatusCode, strings.TrimSpace(string(b)))
	}
	if strings.TrimSpace(string(b)) != "true" {
		return fmt.Errorf("CAS 冲突：索引 %d 已被别人改过", cas)
	}
	return nil
}

func appendAudit(r record) error {
	f, err := os.OpenFile(auditFile, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	defer f.Close()
	return json.NewEncoder(f).Encode(r)
}

func allRecords() ([]record, error) {
	f, err := os.Open(auditFile)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var out []record
	s := bufio.NewScanner(f)
	for s.Scan() {
		var r record
		if err := json.Unmarshal(s.Bytes(), &r); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, nil
}

func authorize(who, svc string) string {
	u, ok := owners[who]
	if !ok {
		return fmt.Sprintf("403 拒绝：用户 %s 不存在", who)
	}
	if u.role == "viewer" {
		return fmt.Sprintf("403 拒绝：%s 只有浏览权限", who)
	}
	if u.role != "admin" && !u.svcs[svc] {
		return fmt.Sprintf("403 拒绝：%s 不负责 %s（负责人才能改）", who, svc)
	}
	return ""
}

func main() {
	if len(os.Args) < 2 {
		fmt.Println("用法：govctl write|read|log|rollback|down ...")
		return
	}
	cmd := os.Args[1]
	switch cmd {
	case "write":
		who, svc, val := os.Args[2], os.Args[3], os.Args[4]
		if msg := authorize(who, svc); msg != "" {
			fmt.Println(msg)
			return
		}
		from, _, err := read(svc)
		if err != nil {
			fmt.Println("写前读失败：", err)
			return
		}
		to, _ := strconv.Atoi(val)
		if err := write(svc, to, 0); err != nil {
			fmt.Println("写入失败：", err)
			return
		}
		_, idx, err := read(svc)
		if err != nil {
			fmt.Println("写后读失败：", err)
			return
		}
		recs, _ := allRecords()
		r := record{ID: len(recs) + 1, Who: who, Svc: svc, From: from, To: to, AfterIndex: idx}
		if err := appendAudit(r); err != nil {
			fmt.Println("审计落盘失败：", err)
			return
		}
		fmt.Printf("成功：#%d %s 把 %s.limit 从 %d 改为 %d（Consul 索引 %d）\n", r.ID, who, svc, from, to, idx)
	case "read":
		v, idx, err := read(os.Args[2])
		if err != nil {
			fmt.Println("读失败：", err)
			return
		}
		fmt.Printf("%s.limit = %d（Consul 索引 %d，服务 SDK 走的就是这条路）\n", os.Args[2], v, idx)
	case "log":
		recs, err := allRecords()
		if err != nil {
			fmt.Println("读审计失败：", err)
			return
		}
		for _, r := range recs {
			fmt.Printf("#%d %-5s %-10s limit %4d → %4d  索引 %d\n", r.ID, r.Who, r.Svc, r.From, r.To, r.AfterIndex)
		}
	case "rollback":
		id, _ := strconv.Atoi(os.Args[2])
		force := len(os.Args) > 3 && os.Args[3] == "--force"
		recs, _ := allRecords()
		var hit record
		for _, r := range recs {
			if r.ID == id {
				hit = r
			}
		}
		if hit.ID == 0 {
			fmt.Printf("回滚失败：审计 #%d 不存在\n", id)
			return
		}
		cas := hit.AfterIndex
		if force {
			var err error
			_, cas, err = read(hit.Svc)
			if err != nil {
				fmt.Println("强制回滚前读失败：", err)
				return
			}
		}
		if err := write(hit.Svc, hit.From, cas); err != nil {
			fmt.Printf("回滚失败：%v（当前值可先 govctl read %s）\n", err, hit.Svc)
			return
		}
		fmt.Printf("回滚成功：%s.limit 恢复为 %d（旧值来自审计 #%d）\n", hit.Svc, hit.From, id)
	case "down":
		// 模拟平台进程不在：直接读 Consul，证明业务不依赖治理平台
		v, _, err := read(os.Args[2])
		if err != nil {
			fmt.Println("读失败：", err)
			return
		}
		fmt.Printf("治理平台进程已退出；直接问 Consul：%s.limit = %d，业务照跑\n", os.Args[2], v)
	}
}
