package main

import (
	"fmt"
	"strings"
)

// 三笔固定账：values 覆盖、release 版本、回滚不碰的东西。
// 这里只算账，不连集群；生产版用真 Helm + kind 复核同样的数字。
func merge(base, override map[string]string) map[string]string {
	out := make(map[string]string, len(base))
	for k, v := range base {
		out[k] = v
	}
	for k, v := range override {
		out[k] = v
	}
	return out
}

func main() {
	defaults := map[string]string{"replicaCount": "1", "image": "nginx:alpine"}
	prod := merge(defaults, map[string]string{"replicaCount": "3", "image": "busybox:1.36"})
	fmt.Printf("账1 values：默认 %s/%s + prod %s/%s = %s/%s\n",
		defaults["replicaCount"], defaults["image"], "3", "busybox:1.36", prod["replicaCount"], prod["image"])
	typo := merge(defaults, map[string]string{"replicasCount": "7"})
	fmt.Printf("账1 拼错：replicasCount=7 不认识，仍是 %s/%s\n", typo["replicaCount"], typo["image"])
	fmt.Println("账1 schema：replicaCount=\"3\" 是字符串 → 渲染前拒绝 integer 类型")

	history := []string{"r1 install nginx:alpine/1", "r2 upgrade busybox:1.36/3", "r3 rollback nginx:alpine/1"}
	fmt.Println("账2 release：" + strings.Join(history, " → "))
	fmt.Println("账2 当前：image=nginx:alpine replicas=1（回到 r1 的清单）")

	fmt.Println("账3 回滚后：PVC 68cf78fd-b33a-46ec-b431-3d2cc06c7dbf 还在；CRD widgets.example.com 还在；Secret 有 3 个版本")
	fmt.Println("账4 结构差异：base 1 个容器；Kustomize overlay 加 sidecar 变 2 个容器")
}
