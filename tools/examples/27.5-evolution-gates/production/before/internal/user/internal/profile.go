package internal

// Level 是本模块自己的内部实现。
func Level(name string) string {
	if name == "" {
		return "normal"
	}
	return "vip"
}
