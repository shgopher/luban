// Go 侧的类型严格性：int64 的 number/string 互斥、time.Time 只吃 RFC 3339、
// 默认解码器忽略未知字段而 DisallowUnknownFields 会报错。
// 运行：go run ./semantics
package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"time"
)

type Payload struct {
	ID    int64 `json:"id"`
	IDStr int64 `json:"id_str,string"`
}

type WithTime struct {
	T time.Time `json:"t"`
}

type Profile struct {
	ID int64 `json:"id"`
}

func unmarshal(raw string, dst any, strict bool) error {
	dec := json.NewDecoder(bytes.NewReader([]byte(raw)))
	if strict {
		dec.DisallowUnknownFields()
	}
	return dec.Decode(dst)
}

func main() {
	var p Payload
	err := unmarshal(`{"id":"9007199254740993"}`, &p, false)
	fmt.Println("string -> int64(无 ,string tag)      =>", errText(err))

	err = unmarshal(`{"id_str":9007199254740993}`, &p, false)
	fmt.Println("number -> int64(带 ,string tag)      =>", errText(err))

	err = unmarshal(`{"id":9007199254740993,"id_str":"9007199254740993"}`, &p, false)
	fmt.Printf("合法形态解码后  ID=%d  IDStr=%d\n", p.ID, p.IDStr)

	var wt WithTime
	err = unmarshal(`{"t":"2026-11-21T19:00:00+08:00"}`, &wt, false)
	zone, offset := wt.T.Zone()
	fmt.Println("RFC3339 带偏移 +08:00                =>", wt.T.Format(time.RFC3339), "UnixMilli=", wt.T.UnixMilli(), "Zone=", fmt.Sprintf("%q offset=%d", zone, offset))

	err = unmarshal(`{"t":"2026-11-21T11:00:00Z"}`, &wt, false)
	zone, offset = wt.T.Zone()
	fmt.Println("RFC3339 UTC 带 Z                     =>", wt.T.Format(time.RFC3339), "UnixMilli=", wt.T.UnixMilli(), "Zone=", fmt.Sprintf("%q offset=%d", zone, offset))

	err = unmarshal(`{"t":1795258800000}`, &wt, false)
	fmt.Println("毫秒时间戳(数字)                     =>", errText(err))

	var prof Profile
	err = unmarshal(`{"id":1,"unknown_new_field":true}`, &prof, false)
	fmt.Println("默认解码器（忽略未知字段）            =>", errText(err), "ID=", prof.ID)

	prof = Profile{}
	err = unmarshal(`{"id":1,"unknown_new_field":true}`, &prof, true)
	fmt.Println("DisallowUnknownFields                =>", errText(err))
}

func errText(err error) string {
	if err == nil {
		return "<nil>"
	}
	return "ERROR: " + err.Error()
}
