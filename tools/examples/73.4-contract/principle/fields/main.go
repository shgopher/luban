// 实测 wire 上的五种写法：缺失 / null / "" / 0 / [] 在 Go 里各自解码成什么。
// 运行：go run ./fields
package main

import (
	"encoding/json"
	"fmt"
)

type Profile struct {
	// 用指针而不是 string：指针为 nil 表示「收到的是 null」，非 nil 表示「收到了字符串」。
	// 字段缺失时不进入这里，必须靠 map 的 key 是否存在（presence）来判断。
	Avatar *string `json:"avatar"`
}

func main() {
	payloads := []string{
		`{"name":"alice"}`,
		`{"name":"alice","avatar":null}`,
		`{"name":"alice","avatar":""}`,
		`{"name":"alice","avatar":0}`,
		`{"name":"alice","avatar":[]}`,
	}
	for _, raw := range payloads {
		var presence map[string]json.RawMessage
		_ = json.Unmarshal([]byte(raw), &presence)
		_, present := presence["avatar"]

		var p Profile
		err := json.Unmarshal([]byte(raw), &p)

		wire := "（缺失）"
		if raw, ok := presence["avatar"]; ok {
			wire = string(raw)
		}
		state := "未设置（字段缺失）"
		switch {
		case err != nil:
			state = "解码报错"
		case !present:
			state = "未设置（字段缺失）"
		case p.Avatar == nil:
			state = "已清空（显式 null）"
		case *p.Avatar == "":
			state = "已清空（空串）"
		default:
			state = "有值：" + *p.Avatar
		}
		fmt.Printf("presence=%-5v wire=%-10s err=%v state=%s\n", present, wire, err, state)
	}
}
