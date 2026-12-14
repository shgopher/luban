package user

import model "example.com/app27/user/internal"

// Level 用户模块自己调用 internal，是允许的；被 order 调用才是违规。
func Level(id string) int { return model.Level(id) }
