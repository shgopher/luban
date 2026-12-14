package main

import (
	"database/sql"
	"flag"
	"fmt"
	"os"
	"strings"

	_ "github.com/go-sql-driver/mysql"
)

const defaultDSN = "root:luban249Qa@tcp(127.0.0.1:13349)/lab249?parseTime=true"

type requirement struct {
	scenario      string
	crossService  bool
	thirdParty    bool
	onlyNotify    bool
	needIsolation bool
	xaReady       bool
	steps         int
	compensable   bool
	recorded      string
	note          string
}

func die(code int, format string, args ...any) {
	fmt.Printf("ERR "+format+"\n", args...)
	os.Exit(code)
}

func compact(err error) string {
	s := err.Error()
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		s = s[:i]
	}
	return s
}

func openDB(dsn string) *sql.DB {
	db, err := sql.Open("mysql", dsn)
	if err == nil {
		err = db.Ping()
	}
	if err != nil {
		die(2, "连不上评审库：%v", compact(err))
	}
	return db
}

// choose 与原理版逐字相同：同一张决策表，换一个数据来源。
func choose(r requirement) string {
	switch {
	case !r.crossService:
		return "本地事务"
	case r.thirdParty && r.onlyNotify:
		return "最大努力通知 + 对账"
	case r.thirdParty:
		return "Saga（第三方步骤排最后）"
	case r.onlyNotify:
		return "本地消息表 / 事务消息"
	case r.xaReady && r.steps <= 2:
		return "2PC / XA"
	case r.needIsolation:
		return "TCC"
	case r.steps >= 3 && r.compensable:
		return "Saga"
	default:
		return "本地消息表 + 对账"
	}
}

func validate(r requirement) {
	if r.steps <= 0 {
		die(3, "约束不合法：steps=%d（步骤数必须 ≥1，评审记录不能空着）", r.steps)
	}
}

func fixtures() []requirement {
	return []requirement{
		{"同库两表转账", false, false, false, false, false, 2, false, "本地事务", "单库"},
		{"支付回调通知商户", true, true, true, false, false, 1, false, "最大努力通知 + 对账", "商户不可控"},
		{"机票 + 酒店 + 租车", true, false, false, false, false, 3, true, "Saga", "三方可退订"},
		{"下单扣库存（防超卖）", true, false, false, true, false, 2, true, "TCC", "库存防超卖"},
		{"两个库短事务且都支持 XA", true, false, false, false, true, 2, false, "2PC / XA", "低并发"},
		{"订单成功后发积分", true, false, true, false, false, 2, false, "本地消息表 / 事务消息", "只需通知"},
		{"第三方开票（不可补偿）", true, true, false, false, false, 4, false, "Saga（第三方步骤排最后）", "人工兜底"},
		{"无隔离要求的三步协同", true, false, false, false, false, 3, true, "Saga", "中间态可读"},
		{"不可补偿且无需隔离的多步", true, false, false, false, false, 3, false, "本地消息表 + 对账", "对账兜底"},
	}
}

func seed(db *sql.DB) {
	exec := func(s string, args ...any) {
		if _, err := db.Exec(s, args...); err != nil {
			die(2, "建表/写入失败：%v", compact(err))
		}
	}
	exec(`CREATE TABLE IF NOT EXISTS tx249_decisions (
		scenario VARCHAR(64) PRIMARY KEY,
		cross_service TINYINT NOT NULL,
		third_party TINYINT NOT NULL,
		only_notify TINYINT NOT NULL,
		need_isolation TINYINT NOT NULL,
		xa_ready TINYINT NOT NULL,
		steps INT NOT NULL,
		compensable TINYINT NOT NULL,
		recorded_model VARCHAR(64) NOT NULL,
		note VARCHAR(128) NOT NULL DEFAULT ''
	) ENGINE=InnoDB`)
	const upsert = `INSERT INTO tx249_decisions
		(scenario,cross_service,third_party,only_notify,need_isolation,xa_ready,steps,compensable,recorded_model,note)
		VALUES (?,?,?,?,?,?,?,?,?,?)
		ON DUPLICATE KEY UPDATE cross_service=VALUES(cross_service), third_party=VALUES(third_party),
		only_notify=VALUES(only_notify), need_isolation=VALUES(need_isolation), xa_ready=VALUES(xa_ready),
		steps=VALUES(steps), compensable=VALUES(compensable), recorded_model=VALUES(recorded_model), note=VALUES(note)`
	for _, r := range fixtures() {
		exec(upsert, r.scenario, r.crossService, r.thirdParty, r.onlyNotify, r.needIsolation,
			r.xaReady, r.steps, r.compensable, r.recorded, r.note)
	}
	fmt.Println("seed：9 条评审记录已 upsert 到 tx249_decisions（不删除任何既有行）")
}

func load(db *sql.DB) []requirement {
	rows, err := db.Query(`SELECT scenario,cross_service,third_party,only_notify,need_isolation,
		xa_ready,steps,compensable,recorded_model,note FROM tx249_decisions ORDER BY scenario`)
	if err != nil {
		die(2, "查询评审记录失败：%v", compact(err))
	}
	defer rows.Close()
	var out []requirement
	for rows.Next() {
		var r requirement
		if err := rows.Scan(&r.scenario, &r.crossService, &r.thirdParty, &r.onlyNotify,
			&r.needIsolation, &r.xaReady, &r.steps, &r.compensable, &r.recorded, &r.note); err != nil {
			die(2, "读评审记录失败：%v", compact(err))
		}
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		die(2, "遍历评审记录失败：%v", compact(err))
	}
	if len(out) == 0 {
		die(3, "评审记录为空：先跑 -seed 写入约束，再跑判定")
	}
	return out
}

// futureVariants 模拟半年后的两次边界变化：库存并回订单库、商户回调改成自有服务。
// 只读内存副本，不改数据库里的记录。
func futureVariants(rows []requirement) []requirement {
	out := make([]requirement, len(rows))
	copy(out, rows)
	for i := range out {
		switch out[i].scenario {
		case "下单扣库存（防超卖）":
			out[i].crossService = false
		case "支付回调通知商户":
			out[i].thirdParty = false
		}
	}
	return out
}

func badStepsFromDB(db *sql.DB) {
	var steps int
	if err := db.QueryRow(`SELECT 0 AS steps`).Scan(&steps); err != nil {
		die(2, "查询失败：%v", compact(err))
	}
	validate(requirement{scenario: "坏记录", steps: steps})
}

func main() {
	dsn := flag.String("dsn", defaultDSN, "MySQL DSN（也可设 LUBAN249_DSN）")
	seedFlag := flag.Bool("seed", false, "建表并 upsert 9 条评审记录")
	dry := flag.Bool("dry-run", false, "只读内存基线，不连库不写库（评审库不可用时的回退）")
	badSteps := flag.Bool("bad-steps", false, "从 MySQL 取一条 steps=0 的坏记录，触发校验失败")
	future := flag.Bool("future", false, "在内存副本上模拟半年后的约束变化，与评审记录对照")
	flag.Parse()
	if v := os.Getenv("LUBAN249_DSN"); v != "" {
		*dsn = v
	}

	var rows []requirement
	if *dry {
		fmt.Println("== dry-run：不连库、不写库 ==")
		rows = fixtures()
	} else {
		db := openDB(*dsn)
		defer db.Close()
		if *badSteps {
			badStepsFromDB(db)
			return
		}
		if *seedFlag {
			seed(db)
		}
		fmt.Println("== 读评审库 tx249_decisions ==")
		rows = load(db)
	}

	if *future {
		variants := futureVariants(rows)
		fmt.Println("== 半年后：约束变了，旧记录还配吗 ==")
		fmt.Printf("%-24s %-24s %-26s %s\n", "场景", "旧记录 / 旧约束", "新约束下的判定", "信号")
		for i, r := range rows {
			validate(r)
			validate(variants[i])
			old, next := choose(r), choose(variants[i])
			mark := "SAME"
			if old != next {
				mark = "REVIEW"
			}
			fmt.Printf("%-24s %-24s %-26s %s\n", r.scenario, r.recorded, next, mark)
		}
		return
	}

	fmt.Printf("%-24s %-26s %-26s %s\n", "场景", "判定器结论", "评审记录", "对账")
	diff := 0
	for _, r := range rows {
		validate(r)
		got := choose(r)
		mark := "OK"
		if got != r.recorded {
			mark = "DIFF"
			diff++
		}
		fmt.Printf("%-24s %-26s %-26s %s\n", r.scenario, got, r.recorded, mark)
	}
	fmt.Printf("\n%d 条记录，%d 条与判定器不一致\n", len(rows), diff)
}
