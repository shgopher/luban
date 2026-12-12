// 原理版：进程内微内核（接口 + 注册表 + 服务查找 + 异常兜底）。
// 不依赖任何外部组件，go run ./host 即可复现全部回显。
package main

import "fmt"

const SPI = "notify/v1" // 内核认的契约版本

// Plugin 就是内核与插件之间的契约：插件实现它，内核只认它。
type Plugin interface {
	Name() string
	SPI() string
	Start(*Kernel)
	Handle(to, msg string) string
	Stop()
}

// Kernel 只做三件不会随业务变的事：插件管理、插件连接、插件通信。
type Kernel struct {
	plugins  map[string]Plugin // 插件管理：有哪些插件
	services map[string]any    // 插件通信：内核中转的服务注册表
}

func NewKernel() *Kernel {
	return &Kernel{plugins: map[string]Plugin{}, services: map[string]any{}}
}

// Load 做契约校验：版本不符直接拒，绝不加载到一半。
func (k *Kernel) Load(p Plugin) bool {
	if p.SPI() != SPI {
		fmt.Printf("[kernel] reject %s: SPI %s != %s\n", p.Name(), p.SPI(), SPI)
		return false
	}
	k.plugins[p.Name()] = p
	p.Start(k)
	fmt.Printf("[kernel] load %s\n", p.Name())
	return true
}

func (k *Kernel) Publish(name string, svc any) { k.services[name] = svc }
func (k *Kernel) Lookup(name string) any       { return k.services[name] }

// Dispatch 是异常兜底：单个插件 panic 不能带崩内核和其他插件。
func (k *Kernel) Dispatch(name, to, msg string) (out string) {
	defer func() {
		if r := recover(); r != nil {
			out = fmt.Sprintf("degraded: %s panic(%v), 走兜底", name, r)
		}
	}()
	p, ok := k.plugins[name]
	if !ok {
		return "degraded: plugin not found, 走兜底"
	}
	return p.Handle(to, msg)
}

func (k *Kernel) Unload(name string) {
	p, ok := k.plugins[name]
	if !ok {
		fmt.Printf("[kernel] unload %s: 不存在\n", name)
		return
	}
	p.Stop()
	delete(k.plugins, name)
	fmt.Printf("[kernel] unload %s\n", name)
}

// ---- 以下都是插件：各自实现 Plugin，彼此不 import ----

type smsPlugin struct{}

func (smsPlugin) Name() string     { return "sms" }
func (smsPlugin) SPI() string      { return SPI }
func (smsPlugin) Start(k *Kernel)  { k.Publish("sms.send", func(to, code string) string { return "sms -> " + to + ": 验证码 " + code }) }
func (smsPlugin) Handle(to, m string) string { return "sms -> " + to + ": " + m }
func (smsPlugin) Stop()            {}

type emailPlugin struct{ send func(string, string) string }

func (emailPlugin) Name() string { return "email" }
func (emailPlugin) SPI() string  { return SPI }
func (e *emailPlugin) Start(k *Kernel) {
	svc, ok := k.Lookup("sms.send").(func(string, string) string)
	if ok {
		e.send = svc // 通过内核拿到 sms 的能力，不 import sms 包
	}
	fmt.Printf("[email] started, 通过内核拿到 sms=%t\n", e.send != nil)
}
func (e *emailPlugin) Handle(to, m string) string {
	if e.send != nil {
		return "email -> " + to + ": " + m + " | " + e.send(to, "1234")
	}
	return "email -> " + to + ": " + m
}
func (emailPlugin) Stop() {}

type badPlugin struct{}

func (badPlugin) Name() string { return "bad" }
func (badPlugin) SPI() string  { return "notify/v2" } // 契约不符
func (badPlugin) Start(*Kernel) {}
func (badPlugin) Handle(string, string) string { return "bad" }
func (badPlugin) Stop()          {}

type boomPlugin struct{}

func (boomPlugin) Name() string { return "boom" }
func (boomPlugin) SPI() string  { return SPI }
func (boomPlugin) Start(*Kernel) {}
func (boomPlugin) Handle(string, string) string { panic("timeout") }
func (boomPlugin) Stop()                        {}

func main() {
	fmt.Println("=== 加载（bad 因版本不符被拒）===")
	k := NewKernel()
	for _, p := range []Plugin{smsPlugin{}, &emailPlugin{}, badPlugin{}, boomPlugin{}} {
		k.Load(p)
	}
	fmt.Println("\n=== 调度（email 经内核用 sms，boom 崩被兜住）===")
	for _, name := range []string{"sms", "email", "boom", "ghost"} {
		fmt.Printf("dispatch %-5s : %s\n", name, k.Dispatch(name, "u1001", "欢迎注册"))
	}
	fmt.Println("\n=== 卸载 boom 后内核与其他插件照常 ===")
	k.Unload("boom")
	fmt.Println("dispatch email:", k.Dispatch("email", "u1001", "欢迎注册"))
	fmt.Println("dispatch boom :", k.Dispatch("boom", "u1001", "欢迎注册"))
}
