package api

// Level 是用户模块公开的读接口。
func Level(name string) string {
	if name == "" {
		return "normal"
	}
	return "vip"
}
