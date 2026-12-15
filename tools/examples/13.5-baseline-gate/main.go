package main

import (
	"fmt"
	"os"
	"strings"
)

type check struct {
	name, observed, expected string
	ok, blocker              bool
}

func values(state string) []check {
	if state == "after" {
		return []check{
			{"passwordauthentication", "no", "no", true, true},
			{"permitrootlogin", "no", "no", true, true},
			{"clientaliveinterval", "300", "<=300 且 >0", true, false},
			{"net.ipv4.ip_forward", "1", "0", false, false},
			{"accept_redirects", "0", "0", true, false},
			{"randomize_va_space", "2", "2", true, false},
			{"audit_rules", "4/4", "4/4", true, true},
			{"empty_password_accounts", "0", "0", true, true},
			{"uid0_only_root", "root", "root", true, true},
			{"container_user", "1000", "非 root", true, true},
			{"container_rootfs_ro", "true", "true", true, false},
		}
	}
	return []check{
		{"passwordauthentication", "yes", "no", false, true},
		{"permitrootlogin", "yes", "no", false, true},
		{"clientaliveinterval", "0", "<=300 且 >0", false, false},
		{"net.ipv4.ip_forward", "1", "0", false, false},
		{"accept_redirects", "0", "0", true, false},
		{"randomize_va_space", "2", "2", true, false},
		{"audit_rules", "0/4", "4/4", false, true},
		{"empty_password_accounts", "0", "0", true, true},
		{"uid0_only_root", "root", "root", true, true},
		{"container_user", "0", "非 root", false, true},
		{"container_rootfs_ro", "false", "true", false, false},
	}
}

func main() {
	state := os.Getenv("STATE")
	if state == "" {
		state = "before"
	}
	role := os.Getenv("ROLE")
	if role == "" {
		role = "gateway"
	}
	fmt.Printf("输入：state=%s role=%s\n", state, role)
	fmt.Println("== 逐项判定 ==")
	pass, scored, blocked := 0, 0, 0
	for _, c := range values(state) {
		verdict := "FAIL"
		if c.ok {
			verdict = "PASS"
		}
		note := ""
		if c.name == "net.ipv4.ip_forward" && c.ok == false && role == "gateway" {
			verdict, note = "EXEMPT", " (gateway 例外，出分母)"
		} else {
			scored++
			if c.ok {
				pass++
			} else {
				if c.blocker || (c.name == "net.ipv4.ip_forward" && role == "host") {
					blocked++
					note = " [阻断项]"
				}
			}
		}
		fmt.Printf("%-4s %-26s %-10s -> %-10s%s\n", verdict, c.name, c.observed, c.expected, note)
	}
	rate := 0.0
	if scored > 0 {
		rate = float64(pass) / float64(scored) * 100
	}
	gate := "FAIL"
	if rate >= 90 && blocked == 0 {
		gate = "PASS"
	}
	fmt.Println("== 统计 ==")
	fmt.Printf("计分 %d/%d = %.1f%%；阻断项失败 %d；门禁 %s\n", pass, scored, rate, blocked, gate)
	if strings.EqualFold(os.Getenv("CI"), "1") && gate == "FAIL" {
		os.Exit(2)
	}
}
