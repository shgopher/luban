# 0.14-minitpl：最小「词法 → 语法 → 语义」流水线

[0.14 文本处理范式](../../../v2/内功/0-内功/0.14-文本处理范式.md) 的配套代码：把 `a=1; b=hello; port=8080;` 解析成键值对。Scanner 与 Parser 两段互不影响。

```bash
cd tools/examples/0.14-minitpl
go run .
```

## 真实输出（go1.27.1 darwin/arm64）

```text
== 输入 "a=1; b=hello; port=8080;"
Token: IDENT(a) ASSIGN(=) NUMBER(1) SEMI(;) IDENT(b) ASSIGN(=) IDENT(hello) SEMI(;) IDENT(port) ASSIGN(=) NUMBER(8080) SEMI(;) EOF()
a      = 1 (int)
b      = "hello" (string)
port   = 8080 (int)

== 输入 "# 服务端口\nport=8080;\nhost=localhost;"
Token: IDENT(port) ASSIGN(=) NUMBER(8080) SEMI(;) IDENT(host) ASSIGN(=) IDENT(localhost) SEMI(;) EOF()
port   = 8080 (int)
host   = "localhost" (string)

== 输入 "a=1; port"
Token: IDENT(a) ASSIGN(=) NUMBER(1) SEMI(;) IDENT(port) EOF()
语法错误: 键 port 后面应该跟 =

== 输入 "a=1; b=2 # 结尾没有分号"
Token: IDENT(a) ASSIGN(=) NUMBER(1) SEMI(;) IDENT(b) ASSIGN(=) NUMBER(2) EOF()
语法错误: 键 b 的值后面应该跟 ;（第 8 个 Token）
```

## 加注释：只改 `scan` 的三行

第二个输入带注释。相对第一版，`scan` 的 `switch` 里只多了这一个分支，`parse` 一个字没动：

```go
case c == '#': // 注释到行尾
	for i < len(rs) && rs[i] != '\n' {
		i++
	}
```

这就是正文说的「两段互不影响」：注释在词法段被吃掉，Parser 根本见不到 `#`。

## 两处刻意留的错

- `scan` 的 `default` 返回错误，而不是跳过：跳过会让 `i` 不前进，变成死循环。
- `parse` 每步都校验 Token 类型：错误里带键名和 Token 序号，能直接定位到行。

## 与正文的对应

| 正文位置 | 这里的文件 |
|---|---|
| 六、可跑的最小实现（`scan` / `parse`） | `main.go` |
| 六、两段互不影响（注释实验） | `main.go` 第 2 个输入 + 本节 diff |
| 六、错误带位置 | `main.go` 第 3、4 个输入 |

正文只贴 `scan` 与 `parse` 两个函数；`dump` 和 `run` 是为了打印出 Token 流与错误而加的脚手架。
