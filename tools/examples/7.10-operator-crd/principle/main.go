// 原理版：纯 Go 走一遍 CRD + Operator 的五笔账，无第三方依赖，输出可手算。
package main

import "fmt"

func main() {
	version, storage, gen, observed := "1.2", "20", 1, 0
	phase, cm := "Pending", "-"
	finalizer, deleting, cleanup, protect := false, false, "ok", false
	show := func(step, note string) {
		fin, del := "no", "no"
		if finalizer {
			fin = "luban.io/cleanup"
		}
		if deleting {
			del = "yes"
		}
		fmt.Printf("%-8s gen=%d obs=%d phase=%-11s cm=%-9s fin=%-17s del=%-3s %s\n", step, gen, observed, phase, cm, fin, del, note)
	}
	reconcile := func() {
		if deleting {
			if !finalizer {
				phase = "Gone"
				return
			}
			if cleanup == "hold" {
				phase = "Terminating"
				return
			}
			finalizer, phase = false, "Gone"
			return
		}
		cm, phase, observed = version+"/"+storage, "Ready", gen // status 由控制器写
	}
	show("create", "spec 1.2/20 刚写入，控制器还没跑")
	reconcile()
	show("reconcile", "建 ConfigMap，写 status=Ready")
	cm = "-" // 外部手工删掉 ConfigMap
	reconcile()
	show("drift", "外部改动被下一轮调谐拉回")
	version, gen = "1.3", 2 // 用户改 spec，generation 自动 +1
	reconcile()
	show("spec", "observed 追上 generation")
	deleting, cleanup, finalizer = true, "hold", true
	reconcile()
	show("delete-1", "清理失败：保留 finalizer，停在 Terminating")
	cleanup = "ok"
	reconcile()
	show("delete-2", "清理成功：摘 finalizer，对象消失")
	protect = true
	if protect {
		fmt.Println("admit    DENY deletion-protection=true：请求在写 etcd 前被拦下")
	}
}
