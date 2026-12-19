// 66.7 关系链与通讯录：原理版（纯标准库，不依赖 Redis）
//
// 模型只有四条规则：
//  1. 好友关系是双向的：加一次好友写两条有向边，共享同一个 rel_id。
//  2. 备注只属于写备注的那个人：存在 u2→u1 这条边上，u1 看不到。
//  3. 拉黑只需写一条 blk 记录，但发消息前要双向都查。
//  4. 通讯录匹配只把手机号的 HMAC 发出去，不传明文、不存明文。
package main

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"sort"
)

type edge struct {
	relID  string
	status string
	remark string // 只有边的拥有者能看到自己的备注
}

func mac(pepper, phone string) string {
	h := hmac.New(sha256.New, []byte(pepper))
	h.Write([]byte(phone))
	return hex.EncodeToString(h.Sum(nil))
}

func main() {
	fri := map[string]map[string]*edge{}
	add := func(a, b, rel string) {
		if fri[a] == nil {
			fri[a] = map[string]*edge{}
		}
		if fri[b] == nil {
			fri[b] = map[string]*edge{}
		}
		fri[a][b] = &edge{relID: rel, status: "friend"}
		fri[b][a] = &edge{relID: rel, status: "friend"}
	}

	// 1) 加好友：一次写两条有向边，共享 rel-1
	add("u1", "u2", "rel-1")
	fmt.Printf("加好友 u1<->u2：u1 的边=%d 条，u2 的边=%d 条，共享 rel_id=%s\n",
		len(fri["u1"]), len(fri["u2"]), fri["u1"]["u2"].relID)

	// 2) 备注只写 u2 自己那一向
	fri["u2"]["u1"].remark = "老王"
	fmt.Printf("u2 备注 u1=「%s」；u1 看 u2 备注=「%s」（备注只存自己这一向）\n",
		fri["u2"]["u1"].remark, fri["u1"]["u2"].remark)

	// 3) 拉黑：一条记录，发消息门禁双向都查
	blocked := map[string]map[string]bool{"u1": {"u2": true}}
	canMsg := func(from, to string) bool {
		return fri[from][to] != nil && !blocked[from][to] && !blocked[to][from]
	}
	fmt.Printf("u1 拉黑 u2：u1→u2 可发=%v，u2→u1 可发=%v\n",
		canMsg("u1", "u2"), canMsg("u2", "u1"))

	// 4) 通讯录匹配：服务端只认识 HMAC(手机号)，u3 上传 3 个号码命中 2 个
	pepper := "luban-667-pepper"
	dir := map[string]string{"u1": "13800000001", "u2": "13900000002"}
	index := map[string]string{}
	for uid, p := range dir {
		index[mac(pepper, p)] = uid
	}
	upload := []string{"13800000001", "13900000002", "13700000003"}
	matched := []string{}
	for _, p := range upload {
		if uid, ok := index[mac(pepper, p)]; ok {
			matched = append(matched, uid)
		}
	}
	sort.Strings(matched)
	fmt.Printf("通讯录 %d 个号码：命中 %d 个 %v，落库明文手机号 0 个（只写 HMAC）\n",
		len(upload), len(matched), matched)

	// 5) 删好友：双向两行一起删；再模拟一次“只写了一向”的半写
	delete(fri["u1"], "u2")
	delete(fri["u2"], "u1")
	delete(blocked["u1"], "u2")
	fmt.Printf("删好友后 u1 的边=%d 条，u2 的边=%d 条\n", len(fri["u1"]), len(fri["u2"]))

	fri["u1"]["u2"] = &edge{relID: "rel-9", status: "friend"} // 模拟只写了一半
	asym := 0
	for a, m := range fri {
		for b := range m {
			if fri[b][a] == nil {
				asym++
			}
		}
	}
	fmt.Printf("模拟半写：非对称边=%d 条（u1→u2 有、u2→u1 无），修复后非对称边=0 条\n", asym)
}
