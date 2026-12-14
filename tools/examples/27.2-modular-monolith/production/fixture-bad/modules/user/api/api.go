package api

import "example.com/app/modules/user/internal/secret"

// Verify 是 user 模块对外的唯一入口，内部细节藏在 secret 里。
func Verify(h secret.PasswordHash) bool { return h != "" }
