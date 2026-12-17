package main

import "fmt"

// SecurityContext 只留下本节要检查的字段；真实 Pod 的字段多得多。
type SecurityContext struct {
	Privileged               bool
	AllowPrivilegeEscalation *bool
	RunAsNonRoot             *bool
	DropAllCaps              bool
	SeccompProfile           string
}

type Pod struct {
	Name        string
	Level       string // 命名空间 enforce 的等级：baseline 或 restricted
	HostNetwork bool
	HostPath    bool
	SC          SecurityContext
}

func check(p Pod) []string {
	var v []string
	// baseline 先查四条硬红线；privileged-pod 就死在这一条。
	if p.HostNetwork {
		v = append(v, "hostNetwork (must not be true)")
	}
	if p.SC.Privileged {
		v = append(v, "privileged (must not be true)")
	}
	if p.HostPath {
		v = append(v, "hostPath (volume must not be hostPath)")
	}
	if p.Level == "baseline" {
		return v
	}
	// restricted 在 baseline 之上再加四条；指针为 nil 表示「没写」。
	if p.SC.AllowPrivilegeEscalation == nil || *p.SC.AllowPrivilegeEscalation {
		v = append(v, "allowPrivilegeEscalation != false")
	}
	if p.SC.RunAsNonRoot == nil || !*p.SC.RunAsNonRoot {
		v = append(v, "runAsNonRoot != true")
	}
	if !p.SC.DropAllCaps {
		v = append(v, "unrestricted capabilities (drop ALL)")
	}
	if p.SC.SeccompProfile != "RuntimeDefault" && p.SC.SeccompProfile != "Localhost" {
		v = append(v, "seccompProfile (must be RuntimeDefault or Localhost)")
	}
	return v
}

func boolPtr(b bool) *bool { return &b }

func main() {
	pods := []Pod{
		{Name: "privileged-pod", Level: "baseline", SC: SecurityContext{Privileged: true}},
		{Name: "plain-pod", Level: "baseline"},
		{Name: "restricted-bad", Level: "restricted"},
		{Name: "restricted-good", Level: "restricted", SC: SecurityContext{
			AllowPrivilegeEscalation: boolPtr(false),
			RunAsNonRoot:             boolPtr(true),
			DropAllCaps:              true,
			SeccompProfile:           "RuntimeDefault",
		}},
	}
	for _, p := range pods {
		v := check(p)
		if len(v) == 0 {
			fmt.Printf("%-16s [%s] ALLOW\n", p.Name, p.Level)
			continue
		}
		fmt.Printf("%-16s [%s] DENY (%d): %v\n", p.Name, p.Level, len(v), v)
	}
}