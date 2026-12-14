package api

import "example.com/app/modules/user/internal/secret"

// VerifyLabel 内部细节仍藏在 secret 里，但只在本模块内使用。
func VerifyLabel() string {
	h := secret.PasswordHash("abc")
	if Verify(h) {
		return "verified"
	}
	return ""
}

func Verify(h secret.PasswordHash) bool { return h != "" }
