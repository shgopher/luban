package main

import (
	"context"
	"fmt"
	"runtime"
	"time"
)

func main() {
	fmt.Printf("env: %s %s/%s GOMAXPROCS=%d\n\n", runtime.Version(), runtime.GOOS, runtime.GOARCH, runtime.GOMAXPROCS(0))

	demoStrategy()
	demoObserver()
	demoTemplate()
	demoChain()
	demoState()
	demoCommand()
	demoIterator()
	demoMediator()
	demoMemento()
	demoVisitor()
	demoInterpreter()
	demoIntegration()
}

func demoStrategy() {
	fmt.Println("① 策略：一张 map 注册表，算 10000 分")
	fmt.Printf("   vip=%d coupon=%d 未知=%d\n\n", price("vip", 10000), price("coupon", 10000), price("unknown", 10000))
}

func demoObserver() {
	fmt.Println("② 观察者：1000 条事件、消费者 1ms/条")
	pub, got, dropped := runDrop(1000, 8, time.Millisecond)
	fmt.Printf("   丢弃+计数：发布 %v，收到 %d，丢弃 %d\n", pub.Round(time.Microsecond), got, dropped)
	pub, got = runBlock(1000, time.Millisecond)
	fmt.Printf("   阻塞：发布 %v，收到 %d\n", pub.Round(time.Millisecond), got)
	pub, got = runCoalesce(1000, time.Millisecond)
	fmt.Printf("   合并最新：发布 %v，收到 %d\n", pub.Round(time.Microsecond), got)

	b, a := leakDemo(true)
	fmt.Printf("   监听 ctx 的 100 个订阅者：goroutine %d → %d\n", b, a)
	b, a = leakDemo(false)
	fmt.Printf("   不监听退出的 100 个：goroutine %d → %d（泄漏 %d 个）\n\n", b, a, a-b)
}

func demoTemplate() {
	fmt.Println("③ 模板方法：嵌入是静默错误，钩子才对")
	c := &CSV{Base: &Base{}}
	fmt.Println("   嵌入版输出：")
	c.Run([]string{"1,2", "3,4"})
	im := Importer{
		Parse: func(row string) (Record, error) { return Record{Row: "csv:" + row}, nil },
		Save:  func(Record) error { return nil },
	}
	n, err := im.Run([]string{"1,2", "3,4"})
	fmt.Printf("   钩子版：解析并保存 %d 行，err=%v\n\n", n, err)
}

func demoChain() {
	fmt.Println("④ 责任链：正常、短路、漏终止")
	o := &Order{ID: "A1", State: Created, Total: 20000}
	h := Chain(payHandler, traced("auth"), traced("trace"))
	fmt.Printf("   正常：err=%v trace=%v state=%s total=%d\n",
		h(context.Background(), o), o.Trace, o.State, o.Total)

	o2 := &Order{ID: "A2", State: Created, Total: 100}
	h2 := Chain(payHandler, guard(false), traced("auth"))
	fmt.Printf("   短路：err=%v trace=%v state=%s\n",
		h2(context.Background(), o2), o2.Trace, o2.State)

	o3 := &Order{ID: "A3", State: Created, Total: 100}
	h3 := Chain(payHandler, silent())
	fmt.Printf("   漏终止：err=%v trace=%v state=%s（业务没执行）\n\n",
		h3(context.Background(), o3), o3.Trace, o3.State)
}

func demoState() {
	fmt.Println("⑤ 状态：4 个状态、3 个事件，表里没有的边就是非法")
	o := &Order{State: Created}
	for _, e := range []Event{EvPay, EvShip, EvClose} {
		ns, err := fire(o.State, e)
		fmt.Printf("   %-8s --%-5s--> %-8s err=%v\n", o.State, eventName[e], ns, err)
		o.State = ns
	}
	_, err := fire(Shipped, EvPay)
	fmt.Printf("   非法边：%v\n\n", err)
}

func demoCommand() {
	fmt.Println("⑥ 命令：执行 3 条、撤销 2 条，队列上限 3")
	total := 0
	q := NewQueue(3)
	push := func(name string, delta int) {
		err := q.Do(Cmd{
			Name: name,
			Do:   func() error { total += delta; return nil },
			Undo: func() error { total -= delta; return nil },
		})
		fmt.Printf("   执行 %-12s total=%d err=%v\n", name, total, err)
	}
	push("add-item:100", 100)
	push("add-item:50", 50)
	push("coupon:-30", -30)
	push("add-item:1", 1) // 队列已满
	for i := 0; i < 2; i++ {
		name, _ := q.UndoLast()
		fmt.Printf("   撤销 %-12s total=%d\n", name, total)
	}
	fmt.Printf("   结果：total=%d，栈里剩 %d 条\n\n", total, q.Len())
}

func demoIterator() {
	fmt.Println("⑦ 迭代器：惰性 + 可组合 + 能提前退出")
	st := &Store{orders: []*Order{
		{ID: "A4", State: Paid},
		{ID: "A5", State: Created},
		{ID: "A6", State: Paid},
	}}
	paid := filter(st.All(), func(o *Order) bool { return o.State == Paid })
	var ids []string
	for o := range paid {
		ids = append(ids, o.ID)
	}
	fmt.Printf("   全量遍历已支付：%v\n", ids)
	for o := range paid {
		fmt.Printf("   提前退出：只处理了 %s 就 break\n\n", o.ID)
		break
	}
}

func demoMediator() {
	fmt.Println("⑧ 中介者：6 个参与者，两两直连 15 条，hub 只连 6 条")
	hub := newChatHub()
	for _, name := range []string{"a", "b", "c", "d", "e", "f"} {
		hub.Join(name)
	}
	deliveries := 0
	for _, from := range []string{"a", "b", "c"} {
		deliveries += hub.Send(from, "hi")
	}
	fmt.Printf("   3 次广播，投递 %d 次；hub 里的参与者 %d 个\n\n", deliveries, hub.Count())
}

func demoMemento() {
	fmt.Println("⑨ 备忘录：浅拷贝的快照会跟着原对象一起变")
	base := doc{Tags: []string{"dev"}, Meta: map[string]string{"team": "growth"}}
	sh := base.snapshotShallow()
	base.Tags[0] = "prod"
	base.Meta["team"] = "infra"
	fmt.Printf("   浅拷贝：snapshot.Tags=%v snapshot.Meta=%v（被污染）\n", sh.Tags, sh.Meta)

	base2 := doc{Tags: []string{"dev"}, Meta: map[string]string{"team": "growth"}}
	dp := base2.snapshotDeep()
	base2.Tags[0] = "prod"
	base2.Meta["team"] = "infra"
	fmt.Printf("   深拷贝：snapshot.Tags=%v snapshot.Meta=%v（独立）\n\n", dp.Tags, dp.Meta)
}

func demoVisitor() {
	fmt.Println("⑩ 访问者：4 种节点 × 2 个操作")
	e := &Add{L: &Num{1}, R: &Mul{L: &Num{2}, R: &Num{3}}}
	p := &printer{}
	Walk(e, p)
	ev := &evaluator{}
	Walk(e, ev)
	fmt.Printf("   访问者：Print=%s Eval=%d\n", p.b.String(), ev.v)
	fmt.Printf("   type switch：Print=%s Eval=%d\n", printTS(e), evalTS(e))
	d := &Div{L: &Num{6}, R: &Num{2}}
	fmt.Printf("   新节点 Div 用旧 type switch：Print=%q Eval=%d（静默错）\n\n", printTSStale(d), evalTSStale(d))
}

func demoInterpreter() {
	fmt.Println("⑪ 解释器：AST + 递归下降，先跑三条表达式")
	cases := []struct {
		src string
		env map[string]int
	}{
		{"1+2*3", nil},
		{"(1+2)*3", nil},
		{"x*2+1", map[string]int{"x": 4}},
	}
	for _, tc := range cases {
		n, err := parse(tc.src)
		if err != nil {
			fmt.Printf("   %-8s 解析失败：%v\n", tc.src, err)
			continue
		}
		fmt.Printf("   %-8s = %d\n", tc.src, n.eval(tc.env))
	}
	if _, err := parse("1+"); err != nil {
		fmt.Printf("   错误输入 \"1+\"：%v\n\n", err)
	}
}

func demoIntegration() {
	fmt.Println("⑫ 拼起来：状态表 + 责任链 + 迭代器 + 撤销栈")
	o := &Order{ID: "A1", State: Created}
	for _, e := range []Event{EvPay, EvShip, EvClose} {
		ns, err := fire(o.State, e)
		fmt.Printf("   状态机 %-8s --%-5s--> %-8s err=%v\n", o.State, eventName[e], ns, err)
		o.State = ns
	}

	o2 := &Order{ID: "A2", State: Created, Total: 20000}
	h := Chain(payHandler, traced("auth"), traced("trace"))
	err := h(context.Background(), o2)
	fmt.Printf("   链 err=%v trace=%v state=%s total=%d\n", err, o2.Trace, o2.State, o2.Total)

	st := &Store{orders: []*Order{
		{ID: "A4", State: Paid},
		{ID: "A5", State: Created},
		{ID: "A6", State: Paid},
	}}
	paid := filter(st.All(), func(o *Order) bool { return o.State == Paid })
	var ids []string
	for o := range paid {
		ids = append(ids, o.ID)
	}
	fmt.Printf("   迭代器已支付=%v\n", ids)

	total := 0
	q := NewQueue(8)
	for _, c := range []struct {
		name  string
		delta int
	}{{"add-item:100", 100}, {"add-item:50", 50}, {"coupon:-30", -30}} {
		name, delta := c.name, c.delta
		_ = q.Do(Cmd{
			Name: name,
			Do:   func() error { total += delta; return nil },
			Undo: func() error { total -= delta; return nil },
		})
	}
	for i := 0; i < 2; i++ {
		_, _ = q.UndoLast()
	}
	fmt.Printf("   撤销栈：执行 3 条、撤销 2 条后 total=%d\n", total)
}
