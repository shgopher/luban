// 原理版：版权指纹登记 → 撞库 → 通知—反通知 → 到期下架 → 水印溯源。
// 只用 Go 标准库，go run ./cmd/principle 直接跑。
package main

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"
	"time"
	"unicode"
)

// norm 去掉空白和标点并转小写，让「改标题、加空格」绕不过正文指纹
func norm(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func fp(s string) string {
	h := sha256.Sum256([]byte(norm(s)))
	return hex.EncodeToString(h[:])[:12]
}

type complaint struct {
	id       int
	content  string
	status   string // pending / noticed / removed / restored
	deadline time.Time
}

func main() {
	now := time.Date(2026, 12, 19, 10, 0, 0, 0, time.UTC)

	// 1. 版权登记与指纹撞库
	aliceBody := "原创摄影教程：光圈、快门与感光度"
	registry := map[string]string{fp(aliceBody): "alice:content1"}
	fmt.Printf("登记 alice content1 指纹=%s\n", fp(aliceBody))
	bobTitle := "转载：摄影教程"
	bobBody := "原创摄影教程：光圈，快门与感光度！" // 改标题、加标点空格
	fmt.Printf("按标题算指纹：bob=%s alice1=%s 命中=%v\n", fp(bobTitle), fp("原创摄影教程：光圈、快门与感光度"), fp(bobTitle) == fp(aliceBody))
	hit, ok := registry[fp(bobBody)]
	fmt.Printf("按正文归一算指纹：bob=%s 命中=%v owner=%s\n", fp(bobBody), ok, hit)

	// 2. 侵权投诉 → 平台通知（48 小时等待反通知）→ 反通知通过恢复
	c1 := complaint{id: 1, content: "content2", status: "pending"}
	c1.status = "noticed"
	c1.deadline = now.Add(48 * time.Hour)
	fmt.Printf("投诉#1 → 通知上传者：状态=%s 截止=%s\n", c1.status, c1.deadline.Format("01-02 15:04"))
	c1.status = "restored" // 收到反通知且复核通过
	fmt.Printf("反通知#1 通过：状态=%s\n", c1.status)

	// 3. 没有反通知：到截止时间自动下架
	c2 := complaint{id: 2, content: "content4", status: "noticed", deadline: now.Add(48 * time.Hour)}
	after := now.Add(49 * time.Hour)
	if c2.status == "noticed" && !after.Before(c2.deadline) {
		c2.status = "removed"
	}
	fmt.Printf("投诉#2 无反馈：截止后状态=%s\n", c2.status)

	// 4. 水印溯源：只带内容 id 无法定位到人；每人一个码才能定位
	userCode := fp("content1:u402:luban-salt")
	watermarks := map[string]string{userCode: "u402"}
	fmt.Printf("共享水印 wm:content:1 → 无法区分查看者\n")
	fmt.Printf("按人水印 %s → 定位用户=%s\n", userCode, watermarks[userCode])
}