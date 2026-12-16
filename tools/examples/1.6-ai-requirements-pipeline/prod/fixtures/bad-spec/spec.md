# SPEC：订单报表导出

## 摘要
把设计文档压到接口与验收字段级。

## 数据模型
导出行字段：order_id、created_at、amount。

## API
GET /reports/orders?from=&to= 返回 task_id；GET /reports/tasks/{id} 返回状态与下载地址。

## 业务逻辑
起止日期必填，跨度不超过 31 天。

## 错误处理
参数错误返回 400；任务不存在返回 404。

## 测试
US-001 → API 两个端点的集成测试。
AC-001 → TODO 测试用例 test_export_rows_and_header，核对行数与表头。
