package main

import "fmt"

// ---------- AST：节点保持傻瓜结构 ----------

type node interface{ eval(env map[string]int) int }

type numNode struct{ v int }
type varNode struct{ name string }
type binNode struct {
	op   byte
	l, r node
}

func (n numNode) eval(map[string]int) int     { return n.v }
func (n varNode) eval(env map[string]int) int { return env[n.name] }
func (n binNode) eval(env map[string]int) int {
	l, r := n.l.eval(env), n.r.eval(env)
	switch n.op {
	case '+':
		return l + r
	case '-':
		return l - r
	case '*':
		return l * r
	case '/':
		return l / r
	}
	return 0
}

// ---------- 词法：只有数字、标识符、四个符号 ----------

type lexer struct {
	s string
	i int
}

func (l *lexer) skip() {
	for l.i < len(l.s) && (l.s[l.i] == ' ' || l.s[l.i] == '\t') {
		l.i++
	}
}

func (l *lexer) peek() byte {
	l.skip()
	if l.i >= len(l.s) {
		return 0
	}
	return l.s[l.i]
}

func (l *lexer) next() byte {
	c := l.peek()
	if c != 0 {
		l.i++
	}
	return c
}

// ---------- 语法：expr := term {(+|-) term} ----------

func parse(s string) (node, error) {
	l := &lexer{s: s}
	n, err := parseSum(l)
	if err != nil {
		return nil, err
	}
	l.skip()
	if l.i != len(l.s) {
		return nil, fmt.Errorf("多余字符 %q", l.s[l.i:])
	}
	return n, nil
}

func parseSum(l *lexer) (node, error) {
	left, err := parseProduct(l)
	if err != nil {
		return nil, err
	}
	for l.peek() == '+' || l.peek() == '-' {
		op := l.next()
		right, err := parseProduct(l)
		if err != nil {
			return nil, err
		}
		left = binNode{op: op, l: left, r: right}
	}
	return left, nil
}

func parseProduct(l *lexer) (node, error) {
	left, err := parseAtom(l)
	if err != nil {
		return nil, err
	}
	for l.peek() == '*' || l.peek() == '/' {
		op := l.next()
		right, err := parseAtom(l)
		if err != nil {
			return nil, err
		}
		left = binNode{op: op, l: left, r: right}
	}
	return left, nil
}

func parseAtom(l *lexer) (node, error) {
	c := l.peek()
	switch {
	case c >= '0' && c <= '9':
		v := 0
		for {
			c = l.peek()
			if c < '0' || c > '9' {
				break
			}
			v = v*10 + int(l.next()-'0')
		}
		return numNode{v: v}, nil
	case c >= 'a' && c <= 'z':
		name := []byte{l.next()}
		return varNode{name: string(name)}, nil
	case c == 0:
		return nil, fmt.Errorf("表达式意外结束")
	case c == '(':
		l.next()
		n, err := parseSum(l)
		if err != nil {
			return nil, err
		}
		if l.next() != ')' {
			return nil, fmt.Errorf("缺少右括号")
		}
		return n, nil
	}
	return nil, fmt.Errorf("无法识别的字符 %q", string(c))
}
