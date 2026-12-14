package order

// NewRule 在冻结旧违规后又引入一条跨模块表访问：门禁应只拦这一条。
func NewRule() string { return "SELECT * FROM user_profile" }
