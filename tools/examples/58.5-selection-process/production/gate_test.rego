package selection

import rego.v1

good := {
	"name": "消息队列选型",
	"today": "2026-12-17",
	"candidates": 4,
	"done": {"problem": true, "veto": true, "poc": true, "security": true, "legal": true, "exit": true, "adr": true, "budget": true},
	"waivers": {},
}

bad := {
	"name": "缓存中间件选型",
	"today": "2026-12-17",
	"candidates": 1,
	"done": {"problem": true, "poc": true, "security": true, "adr": true, "budget": true},
	"waivers": {"legal": "2027-01-31"},
}

test_good_allows if {
	decision.allow == true with input as good
	decision.missing_days == 0 with input as good
}

test_bad_blocks_with_7_days if {
	decision.allow == false with input as bad
	decision.missing_days == 7 with input as bad
	decision.weeks == 2 with input as bad
}

test_bad_lists_blocked_gates if {
	names := decision.blocked with input as bad
	names == ["候选长名单", "否决项", "退出计划"]
}

test_candidates_below_3_blocks if {
	names := decision.blocked with input as bad
	"候选长名单" in names
}

test_valid_waiver_passes if {
	names := decision.blocked with input as bad
	not "法务与采购" in names
}

test_missing_field_blocks if {
	missing := json.patch(good, [{"op": "remove", "path": "/done/budget"}])
	decision.allow == false with input as missing
	decision.missing_days == 1 with input as missing
}

test_expired_waiver_blocks if {
	expired := json.patch(bad, [{"op": "replace", "path": "/waivers/legal", "value": "2026-12-01"}])
	names := decision.blocked with input as expired
	"法务与采购" in names
}