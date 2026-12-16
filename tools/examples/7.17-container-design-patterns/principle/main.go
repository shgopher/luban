// 原理版：用纯 Go 模拟 Pod 内两类容器的启动语义，回答"它怎么动"。
// 三笔账：① Init 按序执行、失败即闸门关闭；② 普通容器（含 Sidecar）并行、无顺序；
// ③ 共享卷让 init 写的文件被主容器读到。不依赖 K8s，go run 即可复现。
package main

import "fmt"

// volume 模拟 Pod 级 emptyDir：所有容器看到同一张表。
type volume map[string]string

// initContainer 返回一个一次性闸门的结果：nil 表示成功退出（exit 0），否则是失败原因。
func initContainer(name string, vol volume) error {
	switch name {
	case "fetch-war":
		vol["/app/sample.war"] = "WAR-BYTES" // 把文件写进共享卷
		return nil
	case "check-config":
		if vol["/etc/app.yaml"] == "" {
			return fmt.Errorf("config missing") // exit != 0，闸门关
		}
		return nil
	}
	return fmt.Errorf("unknown init %s", name)
}

// runInit 按定义顺序逐个跑，前一个成功才跑下一个；全部成功才返回 true。
func runInit(steps []string, vol volume) bool {
	for _, s := range steps {
		if err := initContainer(s, vol); err != nil {
			fmt.Printf("  init %-14s exit!=0 (%v) -> GATE CLOSED, main NOT started\n", s, err)
			return false
		}
		fmt.Printf("  init %-14s exit 0    -> next\n", s)
	}
	return true
}

func main() {
	fmt.Println("账1 init 顺序：fetch-war 成功 -> check-config 缺配置失败")
	v1 := volume{}
	runInit([]string{"fetch-war", "check-config"}, v1)
	fmt.Printf("  共享卷内容: %v\n", v1)

	fmt.Println("账2 init 补齐配置后：两个闸门都过 -> 主容器启动")
	v2 := volume{"/etc/app.yaml": "level=debug"}
	ok := runInit([]string{"fetch-war", "check-config"}, v2)
	fmt.Printf("  all init ok=%v -> main starts, reads war from volume=%s\n", ok, v2["/app/sample.war"])

	fmt.Println("账3 普通容器并行：app 与 log-shipper 无启动顺序，共享同一卷")
	vol3 := volume{}
	app := func() { vol3["/var/log/app.log"] = "line1\nline2" } // 写日志
	shipper := func() { _ = vol3["/var/log/app.log"] }         // 读同一个文件
	app()
	shipper()
	fmt.Printf("  app writes=%q, shipper reads same key=%q\n", vol3["/var/log/app.log"], vol3["/var/log/app.log"])
	fmt.Println("  注意：真实 K8s 里两者并行，谁先谁后不保证；此处串行只为输出确定")
}
