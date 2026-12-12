package main

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"sort"
)

type record struct {
	name   string
	age    int
	zip    string
	gender string
	ill    string
}

var rows = []record{
	{"张伟", 34, "100081", "男", "感冒"},
	{"李娜", 35, "100082", "女", "糖尿病"},
	{"王芳", 36, "100083", "女", "高血压"},
	{"刘强", 37, "100084", "男", "感冒"},
	{"陈静", 38, "100085", "女", "糖尿病"},
	{"杨洋", 39, "100086", "男", "高血压"},
	{"赵敏", 40, "100087", "女", "感冒"},
	{"黄磊", 41, "100088", "男", "糖尿病"},
	{"周涛", 42, "100089", "男", "高血压"},
	{"吴婷", 43, "100081", "女", "感冒"},
}

func analyze(title string, key func(record) string) {
	groups := map[string][]record{}
	for _, r := range rows {
		groups[key(r)] = append(groups[key(r)], r)
	}
	keys := make([]string, 0, len(groups))
	for k := range groups {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	minK, covered := 1<<30, 0
	fmt.Printf("\n=== %s ===\n", title)
	for _, k := range keys {
		g := groups[k]
		if len(g) < minK {
			minK = len(g)
		}
		if len(g) >= 2 {
			covered += len(g)
		}
		ills := map[string]bool{}
		for _, r := range g {
			ills[r.ill] = true
		}
		fmt.Printf("  %-22s %d 条，疾病种类 %d\n", k, len(g), len(ills))
	}
	fmt.Printf("  最小 k = %d；处于“≥2 人不可区分”组内的记录：%d/%d\n", minK, covered, len(rows))
}

func hmacPhone(key, phone string) string {
	m := hmac.New(sha256.New, []byte(key))
	m.Write([]byte(phone))
	return hex.EncodeToString(m.Sum(nil))
}

func main() {
	analyze("去掉姓名后（精确年龄 + 完整邮编 + 性别）", func(r record) string {
		return fmt.Sprintf("%d-%s-%s", r.age, r.zip, r.gender)
	})
	analyze("泛化后（年龄按 10 岁归档 + 邮编前 3 位）", func(r record) string {
		return fmt.Sprintf("%d-%s-%s", r.age/10*10, r.zip[:3], r.gender)
	})

	fmt.Println("\n=== 手机号“哈希脱敏”的真实强度 ===")
	const phoneSpace = 7.0e9
	fmt.Printf("号段空间约 %.1e\n", phoneSpace)
	for _, r := range []struct {
		name string
		hps  float64
	}{{"单核 CPU 1e8 次/秒", 1e8}, {"单卡 GPU 1e10 次/秒", 1e10}} {
		fmt.Printf("无密钥 SHA-256（%s）→ 全量枚举约 %.1f 秒\n", r.name, phoneSpace/r.hps)
	}
	key := "kms-held-key-not-in-code"
	fmt.Printf("HMAC-SHA256(%q, 13800138000) = %s…\n", key, hmacPhone(key, "13800138000")[:16])
	fmt.Println("同一手机号 + 同一密钥 → 同 token（可关联）；换密钥 → 全变（不可关联）")
}
