package user

import userinternal "example.com/luban275/before/internal/user/internal"

// Level 是本模块内部调用，不算跨模块违规。
func Level(name string) string { return userinternal.Level(name) }
