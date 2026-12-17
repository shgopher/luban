package app

import "testing"

// 固定失败用例：演示门禁误杀时怎么从「阻断」退到 report-only。
func TestGate(t *testing.T) {
	t.Fatal("模拟：新门禁规则误杀了本来正常的路径")
}
