package order

import model "example.com/app27/user/internal"

// Check 单独演示 Go 的 internal 可见性规则，不含 import 环。
func Check() bool { return model.Level("1") > 0 }
