// 生产版：用 Go plugin 动态加载 .so，验证契约校验、异常兜底、按配置可退。
// 构建与运行见同目录 run.sh。环境变量 PLUGINS_ENABLED=off 走内置兜底（可退）。
package main

import (
	"fmt"
	"os"
	"plugin"

	"example.com/luban/378/contract"
)

type Kernel struct {
	plugins map[string]contract.Plugin
}

func NewKernel() *Kernel { return &Kernel{plugins: map[string]contract.Plugin{}} }

// load 做两道校验：SPI 版本 + Impl 类型；任一不过就拒绝，不进注册表。
func (k *Kernel) load(path string) error {
	p, err := plugin.Open(path)
	if err != nil {
		return err
	}
	sp, err := p.Lookup("SPI")
	if err != nil {
		return fmt.Errorf("no SPI var: %w", err)
	}
	got := *(sp.(*string))
	if got != contract.SPI {
		return fmt.Errorf("reject: SPI %s != %s", got, contract.SPI)
	}
	sym, err := p.Lookup("Impl")
	if err != nil {
		return fmt.Errorf("no Impl var: %w", err)
	}
	impl, ok := sym.(*contract.Plugin)
	if !ok {
		return fmt.Errorf("Impl is not contract.Plugin")
	}
	k.plugins[(*impl).Name()] = *impl
	fmt.Printf("[kernel] load %s from %s\n", (*impl).Name(), path)
	return nil
}

// dispatch 的 recover 保证单插件 panic 不扩散；返回降级结果而不是崩掉进程。
func (k *Kernel) dispatch(name, to, msg string) (out string) {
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

// builtin 是插件全关时的默认实现：没有插件系统也不至于不可用。
func builtin(to, msg string) string { return "builtin -> " + to + ": " + msg }

func main() {
	base := "production/plugins/"
	k := NewKernel()

	enabled := os.Getenv("PLUGINS_ENABLED")
	if enabled == "off" {
		fmt.Println("[kernel] PLUGINS_ENABLED=off，跳过动态插件，走内置兜底")
		fmt.Println("dispatch email:", builtin("u1001", "欢迎注册"))
		return
	}

	// 故意包含一个不存在的路径，演示加载失败不阻断其余插件。
	for _, path := range []string{
		base + "email.so",
		base + "bad.so",
		base + "boom.so",
		base + "missing.so",
	} {
		if err := k.load(path); err != nil {
			fmt.Println("[kernel]", err)
		}
	}

	fmt.Println("\n=== 调度 ===")
	for _, name := range []string{"email", "boom", "bad", "ghost"} {
		fmt.Printf("dispatch %-5s : %s\n", name, k.dispatch(name, "u1001", "欢迎注册"))
	}
}
