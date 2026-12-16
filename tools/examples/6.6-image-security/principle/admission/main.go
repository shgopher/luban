// 原理版：准入判定最小实现。真实集群里这段逻辑由 cosign + Kyverno/Gatekeeper 做，
// 这里只用 20 行把它「在 Pod 创建前算一遍」，让三条规则看得见。
package main

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
)

type review struct {
	Ref         string `json:"ref"` // sha256:... 或可变 tag
	SignatureOK bool   `json:"signatureOK"`
	FixableHigh int    `json:"fixableHigh"`
	Exempt      bool   `json:"exempt"` // 带 owner 与到期日的豁免
}

func main() {
	b, _ := os.ReadFile(os.Args[1])
	var r review
	if err := json.Unmarshal(b, &r); err != nil {
		panic(err)
	}
	deny := func(s string) { fmt.Printf("DENY  %s (ref=%s)\n", s, r.Ref); os.Exit(1) }
	if !strings.HasPrefix(r.Ref, "sha256:") {
		deny("可变 tag 不可作为信任依据")
	}
	if !r.SignatureOK {
		deny("验签失败")
	}
	if r.FixableHigh > 0 && !r.Exempt {
		deny("有可修高危且无豁免")
	}
	if r.Exempt {
		fmt.Printf("ALLOW 带豁免（必须记录 owner 与到期日）(ref=%s)\n", r.Ref)
		return
	}
	fmt.Printf("ALLOW ref=%s signature=ok fixableHigh=%d\n", r.Ref, r.FixableHigh)
}
