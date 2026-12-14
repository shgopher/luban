package p

import "example.com/cycle/q"

// P 调用 q，q 又调用 p，构成真实 import 环。
func P() string { return q.Q() }
