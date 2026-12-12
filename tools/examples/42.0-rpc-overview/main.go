// 第 42 章概论的配套演示：把「一次本地调用」换成「一次跨机调用」，
// 再看它为什么会写出两种完全不同的失败。
//
// 只依赖标准库：net/rpc 是 Go 自带的、用 gob 编码的 RPC 实现，
// 够用来演示「调用 → 打包 → 走 TCP → 解包 → 执行 → 原路返回」这条链，
// 又不需要装 protoc，读者 clone 下来 go run 就能跑。
package main

import (
	"fmt"
	"net"
	"net/rpc"
	"time"
)

// Args 是一次调用的参数。跨进程时它必须能被编码成字节，
// 所以字段都是可导出的大写字段（小写字段编码不过去）。
type Args struct{ A, B int }

// Arith 是服务端真正干活的类型。net/rpc 把它挂在 "Arith" 这个名字下，
// 客户端靠字符串 "Arith.Add" 找到这个方法。
type Arith int

func (t *Arith) Add(args Args, reply *int) error {
	*reply = args.A + args.B
	return nil
}

// Billing 故意写成不幂等的：每调一次，计数加一。
// 用来演示「客户端重发一次」在服务端是什么样子。
type Billing int

func (t *Billing) Charge(args Args, reply *int) error {
	*t = *t + 1
	*reply = int(*t)
	return nil
}

// ArithClient 就是「客户端 Stub」：它没有业务逻辑，只负责
// 把一次方法调用翻译成「方法名 + 参数」，再把结果拆回来。
// 真实项目里这份代码由 protoc 从 .proto 生成，也可以像这样手写。
type ArithClient struct{ c *rpc.Client }

func (p *ArithClient) Add(a, b int) (int, error) {
	var reply int
	if err := p.c.Call("Arith.Add", Args{A: a, B: b}, &reply); err != nil {
		return 0, err
	}
	return reply, nil
}

func add(a, b int) int { return a + b }

func main() {
	// ① 本地调用：参数进栈，函数返回，中间没有别人。
	const localN = 10_000_000
	sum := 0
	t0 := time.Now()
	for i := 0; i < localN; i++ {
		sum = add(i, i)
	}
	local := time.Since(t0)
	fmt.Printf("① 本地调用 add(i, i) %d 次：%v，平均 %.1f ns/次（最后一次结果 %d）\n",
		localN, local.Round(time.Microsecond), float64(local.Nanoseconds())/localN, sum)

	// ② 同一台机器，换成一个真实 TCP 连接上的 RPC。
	// 端口用 0，让内核分配，避免和本机别的服务撞车。
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		panic(err)
	}
	srv := rpc.NewServer()
	_ = srv.RegisterName("Arith", new(Arith))
	_ = srv.RegisterName("Billing", new(Billing))
	go srv.Accept(ln)
	fmt.Printf("② 服务端监听 %s（同一台机器，回环网卡）\n", ln.Addr())

	cli, err := rpc.Dial("tcp", ln.Addr().String())
	if err != nil {
		panic(err)
	}

	var first int
	start := time.Now()
	if err := cli.Call("Arith.Add", Args{A: 3, B: 4}, &first); err != nil {
		panic(err)
	}
	fmt.Printf("   第一次调用 Arith.Add(3, 4) = %d，耗时 %v（含建连后的第一次往返）\n",
		first, time.Since(start).Round(time.Microsecond))

	const remoteN = 1000
	start = time.Now()
	for i := 0; i < remoteN; i++ {
		var reply int
		if err := cli.Call("Arith.Add", Args{A: i, B: i}, &reply); err != nil {
			panic(err)
		}
	}
	remote := time.Since(start)
	fmt.Printf("   连续调用 %d 次：共 %v，平均 %.1f µs/次\n",
		remoteN, remote.Round(time.Microsecond), float64(remote.Microseconds())/remoteN)

	// ③ 包一层 Stub，写法回到「像本地函数」。
	ac := &ArithClient{c: cli}
	val, err := ac.Add(3, 4)
	fmt.Printf("③ 走 Stub：val, err := cli.Add(3, 4) → %d, %v\n", val, err)

	// ④ 后果一：把远程调用当成本地调用，重发一次就多执行一次。
	var n1, n2 int
	_ = cli.Call("Billing.Charge", Args{A: 1}, &n1)
	_ = cli.Call("Billing.Charge", Args{A: 1}, &n2) // 客户端「超时重发」的动作，在这行就是再发一次
	fmt.Printf("④ 计费服务收到两次 Charge，返回的累计次数：%d → %d（同一笔操作执行了两遍）\n", n1, n2)

	// ⑤ 后果二之一：关掉监听口，已经建好的连接照样能用。
	// 这一条不是凑数——生产上「下线一个实例」就是先关监听，剩下的连接要等它自己走完。
	addr := ln.Addr().String()
	_ = ln.Close()
	time.Sleep(50 * time.Millisecond)
	var still int
	err = cli.Call("Arith.Add", Args{A: 1, B: 2}, &still)
	fmt.Printf("⑤ 关掉监听后再调（复用老连接）：%d，err=%v\n", still, err)

	// ⑥ 后果二之二：对端真的不在时，错误长什么样。
	// 新客户端连的是刚关掉的端口，内核直接拒绝。
	_, dialErr := rpc.Dial("tcp", addr)
	fmt.Printf("⑥ 新客户端连同一个地址：%v\n", dialErr)
	fmt.Println("   （真实网络里它还会长成 timeout、connection reset、context deadline exceeded 等形状）")

	if err != nil || dialErr == nil {
		panic("期望：老连接仍然可用、新连接被拒；实际不是这样，说明环境不同，先别照抄结论")
	}
}
