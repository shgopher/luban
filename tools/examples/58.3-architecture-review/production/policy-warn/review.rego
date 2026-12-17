package review

warn[msg] {
	not input.problem
	msg := "问题定义：没有说清解决什么问题、影响谁"
}

warn[msg] {
	numbers := count([v | v := input.nfrs[_]; is_number(v)])
	numbers < 3
	msg := sprintf("非功能指标：带数字的指标只有 %d 个，至少 3 个", [numbers])
}

warn[msg] {
	object.get(input, "alternatives", 0) < 2
	msg := sprintf("备选方案：只有 %d 个备选，至少 2 个", [object.get(input, "alternatives", 0)])
}

warn[msg] {
	not input.decision
	msg := "决策后果：没有写选了什么、放弃了什么"
}

warn[msg] {
	not input.rollback
	msg := "回滚方案：没有回滚或降级路径"
}

warn[msg] {
	object.get(input, "owner", "") == ""
	msg := "负责人：没有明确 owner，评审后无人跟进"
}