package main

import (
	"fmt"
	"strconv"
	"strings"
)

// backend 按 URL 前缀决定请求由谁处理，复现 APIService 按路径选后端这件事。
func backend(path string) string {
	switch {
	case strings.HasPrefix(path, "/apis/metrics.k8s.io/"):
		return "metrics-server (aggregated)"
	case strings.HasPrefix(path, "/apis/custom.metrics.k8s.io/"):
		return "custom-metrics-adapter (aggregated)"
	default:
		return "kube-apiserver (local)"
	}
}

// milli 把 Kubernetes 数量后缀 m 折算成 0.001 倍，例如 501484m = 501.484。
func milli(s string) float64 {
	if !strings.HasSuffix(s, "m") {
		panic("expected <number>m")
	}
	v, err := strconv.ParseFloat(strings.TrimSuffix(s, "m"), 64)
	if err != nil {
		panic(err)
	}
	return v / 1000
}

func main() {
	for _, p := range []string{
		"/apis/metrics.k8s.io/v1beta1/nodes",
		"/apis/custom.metrics.k8s.io/v1beta1/ns/default/qps",
		"/api/v1/namespaces/default/pods",
	} {
		fmt.Printf("%s -> %s\n", p, backend(p))
	}
	v := milli("501484m")
	fmt.Printf("501484m -> %.3f req/s; target 100 -> %.3fx\n", v, v/100)
	fmt.Printf("log bound: 40 containers * 3 files * 10 MB = %.2f GB\n", float64(40*3*10)/1000)
}
