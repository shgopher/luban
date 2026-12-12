package zero_trust

default allow := false

# 工资单：人、网络、设备、令牌年龄四项都要过。
allow if {
	input.resource == "payroll"
	input.action == "read"
	input.user == "lin"
	input.network == "corp"
	input.deviceHealthy == true
	input.tokenAgeMin <= 15
}

# 公开文档：只读，条件宽松一档，用于演示 fail-open 的适用范围。
allow if {
	input.resource == "docs"
	input.action == "read"
	input.user == "lin"
	input.network == "corp"
	input.tokenAgeMin <= 60
}
