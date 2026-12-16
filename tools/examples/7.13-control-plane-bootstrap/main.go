package main

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

func main() {
	dir, node := "manifests", "d78-control-plane"
	names := []string{"etcd.yaml", "kube-apiserver.yaml", "kube-scheduler.yaml"}
	if err := os.MkdirAll(dir, 0755); err != nil {
		panic(err)
	}
	for _, name := range names {
		body := fmt.Sprintf("apiVersion: v1\nkind: Pod\nmetadata:\n  name: %s\n", strings.TrimSuffix(name, ".yaml"))
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0644); err != nil {
			panic(err)
		}
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		panic(err)
	}
	var found []string
	for _, entry := range entries {
		if !entry.IsDir() && strings.HasSuffix(entry.Name(), ".yaml") {
			found = append(found, strings.TrimSuffix(entry.Name(), ".yaml"))
		}
	}
	sort.Strings(found)
	fmt.Println("输入目录:", dir)
	for _, name := range found {
		fmt.Printf("kubelet 读取 %s -> 创建 Pod %s-%s（不经过 apiserver）\n",
			filepath.Join(dir, name+".yaml"), name, node)
	}
	fmt.Printf("共 %d 个 Static Pod\n", len(found))
}
