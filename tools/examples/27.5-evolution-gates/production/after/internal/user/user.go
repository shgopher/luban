package user

import userinternal "example.com/luban275/after/internal/user/internal"

// Level 保留原来的内部路径，但只有本模块自己能用。
func Level(name string) string { return userinternal.Level(name) }
