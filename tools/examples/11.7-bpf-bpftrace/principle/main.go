package main

import "fmt"

type program struct {
	name                        string
	bounded, helperOK, attached bool
}

func verdict(p program) string {
	switch {
	case !p.bounded:
		return "REJECT: unbounded loop"
	case !p.helperOK:
		return "REJECT: helper not allowed"
	case !p.attached:
		return "LOADED, NO EVENT: not attached"
	}
	return "ATTACHED"
}
func main() {
	events := []string{"trigger.sh", "/bin/ls", "/bin/echo", "/usr/bin/id"}
	limit := 3
	for _, p := range []program{
		{"bad", false, true, true},
		{"no-attach", true, true, false},
		{"bad-helper", true, false, true},
		{"execve", true, true, true},
	} {
		v := verdict(p)
		d, drop := 0, 0
		if v == "ATTACHED" {
			d = min(limit, len(events))
			drop = len(events) - d
		}
		fmt.Printf("%-10s %-28s delivered=%d dropped=%d\n", p.name, v, d, drop)
	}
}
