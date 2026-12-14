package q

import "example.com/cycle/p"

func Q() string { return p.P() }
