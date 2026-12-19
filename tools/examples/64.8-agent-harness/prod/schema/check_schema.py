#!/usr/bin/env python3
"""校验 read_file 工具定义：一份 JSON 文件，两套 schema 口径。

用法：python3 check_schema.py <official_mcp_schema_2025-06-18.json> <read_file.tool.json>

检查项：
  1. 工具对象本身是否符合 MCP 2025-06-18 的 Tool 定义（inputSchema 驼峰）
  2. inputSchema 是否符合 JSON Schema 2020-12 元 schema
  3. 四个参数样例在 inputSchema 上的校验结果
  4. Anthropic Messages 风格的 input_schema 键名直接当 MCP Tool 用会怎样
"""
import json
import sys

import jsonschema
from jsonschema import Draft7Validator, Draft202012Validator

official_path, tool_path = sys.argv[1], sys.argv[2]
official = json.load(open(official_path, encoding="utf-8"))
tool = json.load(open(tool_path, encoding="utf-8"))

# 1. 用官方 schema 里的 definitions.Tool 校验工具对象
root = {
    "$schema": "http://json-schema.org/draft-07/schema#",
    "$ref": "#/definitions/Tool",
    "definitions": official["definitions"],
}
Draft7Validator.check_schema(root)
errs = sorted(Draft7Validator(root).iter_errors(tool), key=lambda e: list(e.path))
print("[1] Tool 对象 vs MCP 2025-06-18 schema:", "通过" if not errs else "失败")
for e in errs:
    print("    -", e.message)

# 2. inputSchema 的 2020-12 元校验
Draft202012Validator.check_schema(tool["inputSchema"])
print("[2] inputSchema 2020-12 元校验: 通过")

# 3. 参数样例
v = Draft202012Validator(tool["inputSchema"])
cases = [
    {"path": "notes.md"},
    {"path": "notes.md", "limit": 2000},
    {"path": 123},
    {"path": "notes.md", "limit": 0},
    {"path": "notes.md", "limit": 2001},
    {},
]
print("[3] 参数样例:")
for c in cases:
    errs = sorted(v.iter_errors(c), key=lambda e: list(e.path))
    if not errs:
        print(f"    {json.dumps(c, ensure_ascii=False)} -> OK")
    else:
        print(f"    {json.dumps(c, ensure_ascii=False)} -> {errs[0].message}")

# 4. Anthropic 风格键名
anthropic_style = {"name": tool["name"], "description": tool["description"],
                   "input_schema": tool["inputSchema"]}
errs = sorted(Draft7Validator(root).iter_errors(anthropic_style), key=lambda e: list(e.path))
print("[4] 把 input_schema 直接当 MCP Tool 用:", "通过" if not errs else f"失败 -> {errs[0].message}")