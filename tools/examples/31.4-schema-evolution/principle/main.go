package main

import "fmt"

type Field struct {
	Typ  string          // int / long / string / enum
	Req  bool
	Enum map[string]bool
}

type Schema map[string]Field
type Event map[string]any

// read 模拟一个消费者读一条事件，返回 OK / 降级 / 失败。
// strict=true 时未知字段、未知枚举直接失败；false 时未知字段忽略、未知枚举走 default。
func read(s Schema, e Event, strict bool) (string, string) {
	for name, f := range s {
		v, has := e[name]
		if !has {
			if f.Req {
				return "失败", "缺必填字段 " + name
			}
			continue
		}
		switch f.Typ {
		case "int":
			n, ok := v.(int64)
			if !ok {
				return "失败", name + " 不是整数"
			}
			if n > 2147483647 || n < -2147483648 {
				return "失败", name + " 超出 int32 范围"
			}
		case "long":
			if _, ok := v.(int64); !ok {
				return "失败", name + " 不是整数"
			}
		case "string":
			if _, ok := v.(string); !ok {
				return "失败", name + " 不是字符串"
			}
		case "enum":
			str, _ := v.(string)
			if !f.Enum[str] {
				if strict {
					return "失败", name + " 未知枚举 " + str
				}
				return "降级", name + " 未知枚举 " + str + " 走 default"
			}
		}
	}
	if strict {
		for name := range e {
			if _, has := s[name]; !has {
				return "失败", "未知字段 " + name
			}
		}
	}
	return "OK", "全部字段可理解"
}

func base() Schema {
	return Schema{
		"id":     {"string", true, nil},
		"amount": {"int", true, nil},
		"status": {"enum", true, map[string]bool{"paid": true, "refund": true}},
	}
}

func clone(s Schema) Schema {
	c := Schema{}
	for k, v := range s {
		c[k] = v
	}
	return c
}

func baseEvent() Event {
	return Event{"id": "o-1", "amount": int64(42), "status": "paid"}
}

type Change struct {
	name        string
	oldS, newS  Schema
	oldE, newE  Event
}

func cases() []Change {
	cs := []Change{}

	s := clone(base())
	s["coupon"] = Field{"string", false, nil}
	e := baseEvent()
	e["coupon"] = "x"
	cs = append(cs, Change{"加可选字段", base(), s, baseEvent(), e})

	s = clone(base())
	s["coupon"] = Field{"string", true, nil}
	e = baseEvent()
	e["coupon"] = "x"
	cs = append(cs, Change{"加必填字段", base(), s, baseEvent(), e})

	oldS := clone(base())
	oldS["coupon"] = Field{"string", false, nil}
	oldE := baseEvent()
	oldE["coupon"] = "x"
	cs = append(cs, Change{"删可选字段", oldS, base(), oldE, baseEvent()})

	oldS = clone(base())
	oldS["promo"] = Field{"string", true, nil}
	oldE = baseEvent()
	oldE["promo"] = "p-1"
	cs = append(cs, Change{"删必填字段", oldS, base(), oldE, baseEvent()})

	s = clone(base())
	delete(s, "amount")
	s["total"] = Field{"int", true, nil}
	e = baseEvent()
	delete(e, "amount")
	e["total"] = int64(42)
	cs = append(cs, Change{"重命名字段", base(), s, baseEvent(), e})

	s = clone(base())
	s["amount"] = Field{"string", true, nil}
	e = baseEvent()
	e["amount"] = "42"
	cs = append(cs, Change{"int 改 string", base(), s, baseEvent(), e})

	s = clone(base())
	s["amount"] = Field{"long", true, nil}
	e = baseEvent()
	e["amount"] = int64(42)
	cs = append(cs, Change{"int 加宽 long", base(), s, baseEvent(), e})

	e = baseEvent()
	e["amount"] = int64(3000000000)
	cs = append(cs, Change{"加宽但值超范围", base(), s, baseEvent(), e})

	s = clone(base())
	s["status"] = Field{"enum", true, map[string]bool{"paid": true, "refund": true, "partial_refund": true}}
	e = baseEvent()
	e["status"] = "partial_refund"
	cs = append(cs, Change{"加枚举值", base(), s, baseEvent(), e})

	oldS = clone(base())
	oldS["status"] = Field{"enum", true, map[string]bool{"paid": true, "refund": true, "partial_refund": true}}
	oldE = baseEvent()
	oldE["status"] = "partial_refund"
	cs = append(cs, Change{"删枚举值", oldS, base(), oldE, baseEvent()})

	return cs
}

func main() {
	fmt.Println("宽松读取：未知字段忽略，未知枚举走 default")
	for _, c := range cases() {
		b, br := read(c.newS, c.oldE, false) // BACKWARD：新消费者读旧事件
		f, fr := read(c.oldS, c.newE, false) // FORWARD：旧消费者读新事件
		fmt.Printf("%-16s B=%-4s(%s) F=%-4s(%s)\n", c.name, b, br, f, fr)
	}
	c := cases()[1] // 加必填字段
	b, _ := read(c.newS, c.oldE, true)
	f, _ := read(c.oldS, c.newE, true)
	fmt.Printf("严格解析·加必填字段：B=%s F=%s\n", b, f)
}
