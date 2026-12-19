// 原理版：一条内容从「机审中」到终态，重复/伪造/迟到的回调怎么被挡住。
// 只用标准库：go run ./principle
package main

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"
)

type status string
type visibility string

const (
	machineReviewing status     = "machine_reviewing"
	humanReviewing   status     = "human_reviewing"
	published        status     = "published"
	rejected         status     = "rejected"
	private          visibility = "private"
	public           visibility = "public"
)

type rule struct {
	from []status
	to   status
	vis  visibility
}

// 回调类型 -> 合法起始状态（条件更新的 WHERE）。不在 from 里的状态，UPDATE 影响 0 行。
var rules = map[string]rule{
	"machine_pass":       {[]status{machineReviewing}, published, public},
	"machine_uncertain":  {[]status{machineReviewing}, humanReviewing, private},
	"post_review_reject": {[]status{published}, rejected, private},
	"human_pass":         {[]status{humanReviewing}, published, public},
	"human_reject":       {[]status{humanReviewing}, rejected, private},
	"review_pass":        {[]status{rejected}, published, public},
}

func main() {
	secret := []byte("demo-secret")
	cur := struct {
		status status
		vis    visibility
		trace  []string
	}{machineReviewing, private, []string{"machine_reviewing/private"}}
	seen := map[string]bool{} // 去重表：audit_id 只处理一次

	sign := func(auditID, kind string) string {
		m := hmac.New(sha256.New, secret)
		fmt.Fprintf(m, "%s|%s", auditID, kind)
		return hex.EncodeToString(m.Sum(nil))
	}
	apply := func(auditID, kind, sig string) {
		if sig != sign(auditID, kind) {
			fmt.Printf("%-4s %-20s -> 验签失败，丢弃\n", auditID, kind)
			return
		}
		if seen[auditID] {
			fmt.Printf("%-4s %-20s -> 重复回调，跳过\n", auditID, kind)
			return
		}
		seen[auditID] = true
		r, ok := rules[kind]
		allow := ok
		if ok {
			allow = false
			for _, f := range r.from {
				if cur.status == f {
					allow = true
				}
			}
		}
		if !allow {
			fmt.Printf("%-4s %-20s -> 当前 %s 不允许，affected rows=0，丢弃\n", auditID, kind, cur.status)
			return
		}
		cur.status, cur.vis = r.to, r.vis
		cur.trace = append(cur.trace, string(r.to)+"/"+string(r.vis))
		fmt.Printf("%-4s %-20s -> %s/%s（affected rows=1）\n", auditID, kind, r.to, r.vis)
	}

	apply("m1", "machine_pass", sign("m1", "machine_pass"))             // 机审通过 -> 上线
	apply("m1", "machine_pass", sign("m1", "machine_pass"))             // 同一 audit_id 重复投递 -> 跳过
	apply("f1", "human_pass", "deadbeef-forged")                        // 伪造签名 -> 验签失败
	apply("r1", "post_review_reject", sign("r1", "post_review_reject")) // 举报复审驳回 -> 下线
	apply("m2", "machine_pass", sign("m2", "machine_pass"))             // 另一路旧通过结果迟到 -> 拦住
	fmt.Println("最终状态:", cur.status, cur.vis)
	fmt.Println("状态轨迹:", strings.Join(cur.trace, " -> "))
}
