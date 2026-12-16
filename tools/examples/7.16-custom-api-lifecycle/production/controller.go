package main

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"strings"
)

type minerSet struct {
	Metadata struct {
		Generation int `json:"generation"`
	} `json:"metadata"`
	Status struct {
		ObservedGeneration int `json:"observedGeneration"`
	} `json:"status"`
}

func kubectl(args ...string) string {
	cluster := os.Getenv("LUBAN716_CLUSTER")
	if cluster == "" {
		cluster = "d78-control-plane"
	}
	all := append([]string{"exec", cluster, "kubectl"}, args...)
	out, err := exec.Command("docker", all...).CombinedOutput()
	if err != nil {
		return "ERR: " + err.Error() + " | " + strings.TrimSpace(string(out))
	}
	return strings.TrimSpace(string(out))
}

func main() {
	raw := kubectl("get", "minerset", "ms-1", "-n", "luban716", "-o", "json")
	var cur minerSet
	if err := json.Unmarshal([]byte(raw), &cur); err != nil {
		fmt.Println("解析失败：", raw)
		return
	}
	fmt.Printf("controller: generation=%d observedGeneration=%d\n", cur.Metadata.Generation, cur.Status.ObservedGeneration)
	if cur.Status.ObservedGeneration == cur.Metadata.Generation {
		fmt.Println("controller: 无需调谐")
		return
	}
	patch := fmt.Sprintf(`{"status":{"observedGeneration":%d,"ready":3}}`, cur.Metadata.Generation)
	fmt.Println("controller:", kubectl("patch", "minerset", "ms-1", "-n", "luban716", "--subresource=status", "--type=merge", "-p", patch))
	fmt.Println("status:", kubectl("get", "minerset", "ms-1", "-n", "luban716", "-o", "jsonpath={.status.observedGeneration} {.status.ready}"))
}
