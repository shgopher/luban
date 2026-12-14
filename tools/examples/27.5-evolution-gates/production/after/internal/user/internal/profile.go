package internal

// Level 仍在本模块内部，外面的模块看不到这个包。
func Level(name string) string {
	if name == "" {
		return "normal"
	}
	return "vip"
}
