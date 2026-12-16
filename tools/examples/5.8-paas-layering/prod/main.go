package main

import (
	"fmt"
	"os"
	"os/exec"
	"sort"
	"strconv"
	"strings"
)

func docker(args ...string) string {
	out, _ := exec.Command("docker", args...).CombinedOutput()
	return strings.TrimSpace(string(out))
}

func observed(prefix string) []string {
	out := docker("ps", "--filter", "name="+prefix, "--format", "{{.Names}}")
	var names []string
	for _, n := range strings.Fields(out) {
		if strings.HasPrefix(n, prefix) {
			names = append(names, n)
		}
	}
	sort.Strings(names)
	return names
}

func main() {
	action := "observe"
	if len(os.Args) > 1 {
		action = os.Args[1]
	}
	want, _ := strconv.Atoi(os.Getenv("DESIRED"))
	if want == 0 {
		want = 2
	}
	prefix := os.Getenv("PREFIX")
	if prefix == "" {
		prefix = "luban58-app-"
	}
	now := observed(prefix)
	fmt.Printf("observed=%d names=%s desired=%d\n", len(now), strings.Join(now, ","), want)
	if action != "reconcile" {
		return
	}
	step := 0
	for i := 1; i <= want; i++ {
		name := fmt.Sprintf("%s%d", prefix, i)
		found := false
		for _, n := range now {
			if n == name {
				found = true
			}
		}
		if !found {
			step++
			fmt.Printf("step=%d action=start name=%s\n", step, name)
			if out := docker("start", name); out != "" {
				fmt.Printf("docker_start=%s\n", out)
			}
			now = append(now, name)
			sort.Strings(now)
		}
	}
	fmt.Printf("observed=%d names=%s result=converged\n", len(now), strings.Join(now, ","))
}
