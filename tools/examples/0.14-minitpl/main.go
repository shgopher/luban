// 最小「词法 → 语法 → 语义」流水线：把 `a=1; b=hello;` 解析成键值对。
// 三段各自只认一件事：Scanner 认字符，Parser 认结构，main 里的打印才是业务动作。
package main

import (
	"fmt"
	"strconv"
	"unicode"
)

type tokKind int

const (
	tIdent tokKind = iota
	tNumber
	tAssign
	tSemi
	tEOF
)

func (k tokKind) String() string {
	switch k {
	case tIdent:
		return "IDENT"
	case tNumber:
		return "NUMBER"
	case tAssign:
		return "ASSIGN"
	case tSemi:
		return "SEMI"
	default:
		return "EOF"
	}
}

type token struct {
	kind tokKind
	lit  string
}

// Scanner：字节流 → Token 流。它只认「词」，不认「结构」。
func scan(src string) ([]token, error) {
	var ts []token
	rs := []rune(src)
	for i := 0; i < len(rs); {
		c := rs[i]
		switch {
		case unicode.IsSpace(c):
			i++
		case c == '#': // 注释到行尾。加注释语法时只动这三行，parse 一个字都不用改
			for i < len(rs) && rs[i] != '\n' {
				i++
			}
		case c == '=':
			ts = append(ts, token{tAssign, "="})
			i++
		case c == ';':
			ts = append(ts, token{tSemi, ";"})
			i++
		case unicode.IsDigit(c):
			j := i
			for j < len(rs) && unicode.IsDigit(rs[j]) {
				j++
			}
			ts = append(ts, token{tNumber, string(rs[i:j])})
			i = j
		case unicode.IsLetter(c):
			j := i
			for j < len(rs) && (unicode.IsLetter(rs[j]) || unicode.IsDigit(rs[j])) {
				j++
			}
			ts = append(ts, token{tIdent, string(rs[i:j])})
			i = j
		default:
			return nil, fmt.Errorf("第 %d 个字符 %q 不在词法里", i+1, c)
		}
	}
	return append(ts, token{tEOF, ""}), nil
}

// Parser：Token 流 → 结构（这里是一个切片，相当于最小的 DOM）。
// 它只认「结构」：先键名、再等号、再值、最后分号。
type kv struct {
	key, val string
	isNum    bool
}

func parse(ts []token) ([]kv, error) {
	var out []kv
	i := 0
	for ts[i].kind != tEOF {
		if ts[i].kind != tIdent {
			return nil, fmt.Errorf("第 %d 个 Token 应该是键名，实际是 %s", i+1, ts[i].kind)
		}
		key := ts[i].lit
		i++
		if ts[i].kind != tAssign {
			return nil, fmt.Errorf("键 %s 后面应该跟 =", key)
		}
		i++
		if ts[i].kind != tIdent && ts[i].kind != tNumber {
			return nil, fmt.Errorf("键 %s 后面缺少值", key)
		}
		val, isNum := ts[i].lit, ts[i].kind == tNumber
		i++
		if ts[i].kind != tSemi {
			return nil, fmt.Errorf("键 %s 的值后面应该跟 ;（第 %d 个 Token）", key, i+1)
		}
		i++
		out = append(out, kv{key, val, isNum})
	}
	return out, nil
}

func dump(ts []token) string {
	s := ""
	for _, t := range ts {
		s += fmt.Sprintf("%s(%s) ", t.kind, t.lit)
	}
	return s
}

func run(src string) {
	fmt.Printf("== 输入 %q\n", src)
	ts, err := scan(src)
	if err != nil {
		fmt.Println("词法错误:", err)
		return
	}
	fmt.Println("Token:", dump(ts))
	kvs, err := parse(ts)
	if err != nil {
		fmt.Println("语法错误:", err)
		return
	}
	for _, e := range kvs {
		if e.isNum {
			n, _ := strconv.Atoi(e.val)
			fmt.Printf("%-6s = %d (int)\n", e.key, n)
		} else {
			fmt.Printf("%-6s = %q (string)\n", e.key, e.val)
		}
	}
}

func main() {
	run("a=1; b=hello; port=8080;")
	fmt.Println()
	run("# 服务端口\nport=8080;\nhost=localhost;")
	fmt.Println()
	run("a=1; port")
	fmt.Println()
	run("a=1; b=2 # 结尾没有分号")
}
