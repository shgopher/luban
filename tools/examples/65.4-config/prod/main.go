package main

// 生产版：PostgreSQL 16 上跑通租户配置的版本化、fail-closed 校验、迁移链、回滚与审计。
// 练习库可丢弃，运行前会重建表；输出里的租户与配置都是算例数据。

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

type kv map[string]any

type migrator struct {
	from, to int
	apply    func(kv) (kv, string)
}

func clone(c kv) kv {
	n := kv{}
	for k, v := range c {
		n[k] = v
	}
	return n
}

var chain = []migrator{
	{1, 2, func(c kv) (kv, string) {
		n := clone(c)
		rename := map[string]string{"cn-north": "cn", "cn-east": "cn", "eu-west": "eu"}
		old, _ := n["region"].(string)
		if r, ok := rename[old]; ok {
			n["region"] = r
		} else if old != "cn" && old != "eu" && old != "us" {
			return nil, fmt.Sprintf("region=%q 没有映射规则，停链", old)
		}
		if s, ok := n["timeout_s"].(string); ok {
			var f float64
			fmt.Sscanf(s, "%f", &f)
			n["timeout_s"] = f
		}
		if _, ok := n["sso"]; !ok {
			n["sso"] = false
		}
		return n, "region 重命名映射 + timeout_s 字符串转数字 + 补 sso=false"
	}},
	{2, 3, func(c kv) (kv, string) {
		n := clone(c)
		if _, ok := n["retention_days"]; !ok {
			n["retention_days"] = float64(90)
		}
		return n, "新增 retention_days=90（默认值，不覆盖已有值）"
	}},
}

func validate(c kv) []string {
	var errs []string
	region, ok := c["region"].(string)
	if !ok {
		errs = append(errs, "region 缺失或不是字符串")
	} else {
		switch region {
		case "cn", "eu", "us":
		default:
			errs = append(errs, fmt.Sprintf("region=%q 不在枚举 {cn,eu,us}", region))
		}
	}
	if t, ok := c["timeout_s"].(float64); ok {
		if t < 1 || t > 300 {
			errs = append(errs, fmt.Sprintf("timeout_s=%.0f 越界 [1,300]", t))
		}
	} else {
		errs = append(errs, "timeout_s 缺失或不是数字")
	}
	if sso, _ := c["sso"].(bool); sso {
		if m, _ := c["sso_meta"].(string); m == "" {
			errs = append(errs, "sso=true 但缺 sso_meta（跨字段依赖）")
		}
	}
	if r, ok := c["retention_days"].(float64); ok {
		if r < 30 || r > 365 {
			errs = append(errs, fmt.Sprintf("retention_days=%.0f 越界 [30,365]", r))
		}
	} else {
		errs = append(errs, "retention_days 缺失或不是数字")
	}
	return errs
}

func must(err error) {
	if err != nil {
		panic(err)
	}
}

func printDBError(label string, err error) {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		fmt.Printf("   %s: ERROR [%s] %s\n", label, pgErr.Code, pgErr.Message)
		return
	}
	fmt.Printf("   %s: %v\n", label, err)
}

func countRevisions(ctx context.Context, conn *pgx.Conn, tenant string) int {
	var n int
	must(conn.QueryRow(ctx, `SELECT count(*) FROM config_revision WHERE tenant_id=$1`, tenant).Scan(&n))
	return n
}

func currentConfig(ctx context.Context, conn *pgx.Conn, tenant string) (kv, int) {
	var cfg kv
	var v int
	must(conn.QueryRow(ctx, `SELECT config, config_version FROM tenant_config WHERE tenant_id=$1`, tenant).Scan(&cfg, &v))
	return cfg, v
}

func seed(ctx context.Context, conn *pgx.Conn, tenant string, cfg kv, ver int) {
	b, err := json.Marshal(cfg)
	must(err)
	tx, err := conn.Begin(ctx)
	must(err)
	defer tx.Rollback(ctx)
	_, err = tx.Exec(ctx, `INSERT INTO tenant_config(tenant_id, config, config_version) VALUES($1, $2, $3)`, tenant, b, ver)
	must(err)
	_, err = tx.Exec(ctx, `INSERT INTO config_revision(tenant_id, revision, config, config_version, actor, reason, approval_no)
		VALUES($1, 1, $2, $3, 'seed', '初始导入', '')`, tenant, b, ver)
	must(err)
	must(tx.Commit(ctx))
}

func nextRevision(ctx context.Context, tx pgx.Tx, tenant string) int {
	var n int
	must(tx.QueryRow(ctx, `SELECT coalesce(max(revision), 0) + 1 FROM config_revision WHERE tenant_id=$1`, tenant).Scan(&n))
	return n
}

// migrate 在一个事务里完成：行锁 → 逐节迁移 → 校验 → 更新配置 → 追加修订。
// 任何一步失败都整体回滚，不写半成品。
func migrate(ctx context.Context, conn *pgx.Conn, tenant, actor, reason, approval string) ([]string, error) {
	tx, err := conn.Begin(ctx)
	must(err)
	defer tx.Rollback(ctx)

	var cfg kv
	var v int
	err = tx.QueryRow(ctx, `SELECT config, config_version FROM tenant_config WHERE tenant_id=$1 FOR UPDATE`, tenant).Scan(&cfg, &v)
	if err != nil {
		return nil, err
	}
	if v == 3 {
		must(tx.Commit(ctx))
		return []string{"已是 v3，无需迁移"}, nil
	}
	cur := cfg
	steps := []string{}
	for _, m := range chain {
		if m.from != v {
			continue
		}
		next, desc := m.apply(cur)
		if next == nil {
			return steps, fmt.Errorf("v%d→v%d 无法自动迁移：%s", m.from, m.to, desc)
		}
		cur = next
		steps = append(steps, fmt.Sprintf("v%d→v%d: %s", m.from, m.to, desc))
		v = m.to
	}
	if errs := validate(cur); len(errs) > 0 {
		return steps, fmt.Errorf("迁移后校验失败：%v", errs)
	}
	b, err := json.Marshal(cur)
	must(err)
	_, err = tx.Exec(ctx, `UPDATE tenant_config SET config=$2, config_version=$3, updated_at=now() WHERE tenant_id=$1`, tenant, b, v)
	must(err)
	rev := nextRevision(ctx, tx, tenant)
	_, err = tx.Exec(ctx, `INSERT INTO config_revision(tenant_id, revision, config, config_version, actor, reason, approval_no)
		VALUES($1, $2, $3, $4, $5, $6, $7)`, tenant, rev, b, v, actor, reason, approval)
	must(err)
	must(tx.Commit(ctx))
	return steps, nil
}

func updateConfig(ctx context.Context, conn *pgx.Conn, tenant, actor, reason, approval string, mutate func(kv)) (int, error) {
	tx, err := conn.Begin(ctx)
	must(err)
	defer tx.Rollback(ctx)
	var cfg kv
	var v int
	err = tx.QueryRow(ctx, `SELECT config, config_version FROM tenant_config WHERE tenant_id=$1 FOR UPDATE`, tenant).Scan(&cfg, &v)
	if err != nil {
		return 0, err
	}
	n := clone(cfg)
	mutate(n)
	if errs := validate(n); len(errs) > 0 {
		return 0, fmt.Errorf("校验失败，拒绝落库：%v", errs)
	}
	b, err := json.Marshal(n)
	must(err)
	_, err = tx.Exec(ctx, `UPDATE tenant_config SET config=$2, updated_at=now() WHERE tenant_id=$1`, tenant, b)
	must(err)
	rev := nextRevision(ctx, tx, tenant)
	_, err = tx.Exec(ctx, `INSERT INTO config_revision(tenant_id, revision, config, config_version, actor, reason, approval_no)
		VALUES($1, $2, $3, $4, $5, $6, $7)`, tenant, rev, b, v, actor, reason, approval)
	must(err)
	must(tx.Commit(ctx))
	return rev, nil
}

// rollback 不删历史：用旧 revision 的值生成一条新 revision。
func rollback(ctx context.Context, conn *pgx.Conn, tenant string, toRev int, actor, reason, approval string) (int, error) {
	tx, err := conn.Begin(ctx)
	must(err)
	defer tx.Rollback(ctx)
	var oldCfg kv
	var oldVer int
	err = tx.QueryRow(ctx, `SELECT config, config_version FROM config_revision WHERE tenant_id=$1 AND revision=$2`, tenant, toRev).Scan(&oldCfg, &oldVer)
	if err != nil {
		return 0, err
	}
	if errs := validate(oldCfg); len(errs) > 0 {
		return 0, fmt.Errorf("旧 revision 校验失败，拒绝回滚：%v", errs)
	}
	b, err := json.Marshal(oldCfg)
	must(err)
	_, err = tx.Exec(ctx, `UPDATE tenant_config SET config=$2, config_version=$3, updated_at=now() WHERE tenant_id=$1`, tenant, b, oldVer)
	must(err)
	rev := nextRevision(ctx, tx, tenant)
	_, err = tx.Exec(ctx, `INSERT INTO config_revision(tenant_id, revision, config, config_version, actor, reason, approval_no)
		VALUES($1, $2, $3, $4, $5, $6, $7)`, tenant, rev, b, oldVer, actor, reason, approval)
	must(err)
	must(tx.Commit(ctx))
	return rev, nil
}

func main() {
	ctx := context.Background()
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		url = "postgres://luban:luban@127.0.0.1:5432/luban?sslmode=disable"
	}
	conn, err := pgx.Connect(ctx, url)
	must(err)
	defer conn.Close(ctx)

	var pgVersion string
	must(conn.QueryRow(ctx, `SELECT version()`).Scan(&pgVersion))
	fmt.Println("环境:", pgVersion)

	schema, err := os.ReadFile("schema.sql")
	must(err)
	_, err = conn.Exec(ctx, string(schema))
	must(err)
	fmt.Println("① 建表：tenant_config + config_revision + v3 CHECK 约束 + 只追加触发器")

	seed(ctx, conn, "T1042", kv{"region": "cn-north", "timeout_s": "45"}, 1)
	seed(ctx, conn, "T2211", kv{"region": "xx", "timeout_s": "30"}, 1)
	fmt.Println("   已导入两个 v1 历史租户：T1042（cn-north）、T2211（xx）")
	fmt.Println()

	fmt.Println("② 迁移链 v1→v2→v3（事务 + 行锁；失败停链不写半成品）")
	steps, err := migrate(ctx, conn, "T1042", "alice", "发布 v3 配置结构", "CHG-2026-1201")
	must(err)
	for _, s := range steps {
		fmt.Println("  ", s)
	}
	cfg, v := currentConfig(ctx, conn, "T1042")
	fmt.Printf("   T1042 迁移后 v%d: region=%v timeout_s=%v sso=%v retention_days=%v，revision 数 %d\n",
		v, cfg["region"], cfg["timeout_s"], cfg["sso"], cfg["retention_days"], countRevisions(ctx, conn, "T1042"))

	again, err := migrate(ctx, conn, "T1042", "alice", "重跑迁移任务", "CHG-2026-1201")
	must(err)
	fmt.Printf("   再次迁移（幂等）: %s，revision 数仍为 %d\n", again[0], countRevisions(ctx, conn, "T1042"))

	badSteps, err := migrate(ctx, conn, "T2211", "alice", "批量迁移", "CHG-2026-1201")
	if err != nil {
		fmt.Printf("   T2211 迁移停链: %v\n", err)
		fmt.Printf("   已执行步骤数: %d → 事务回滚；config_version 仍为 %d，revision 数仍为 %d，进人工迁移队列\n",
			len(badSteps), func() int { _, x := currentConfig(ctx, conn, "T2211"); return x }(), countRevisions(ctx, conn, "T2211"))
	}
	fmt.Println()

	fmt.Println("③ 失败路径一：绕过应用校验直接写非法 v3 配置，数据库 CHECK 约束拒绝（fail-closed）")
	badCases := []struct {
		label string
		cfg   kv
	}{
		{"region=eu-west", kv{"region": "eu-west", "timeout_s": float64(120), "sso": false, "retention_days": float64(90)}},
		{"timeout_s=600", kv{"region": "eu", "timeout_s": float64(600), "sso": false, "retention_days": float64(90)}},
		{"sso=true 缺 sso_meta", kv{"region": "eu", "timeout_s": float64(120), "sso": true, "retention_days": float64(90)}},
	}
	for i, bc := range badCases {
		b, _ := json.Marshal(bc.cfg)
		_, err := conn.Exec(ctx, `INSERT INTO tenant_config(tenant_id, config, config_version) VALUES($1, $2, 3)`,
			fmt.Sprintf("T-BAD%d", i+1), b)
		printDBError("拒绝 "+bc.label, err)
	}
	var total int
	must(conn.QueryRow(ctx, `SELECT count(*) FROM tenant_config`).Scan(&total))
	fmt.Printf("   tenant_config 行数仍为 %d：三条非法配置一条都没写进去\n", total)
	fmt.Println()

	fmt.Println("④ 失败路径二：旧平台（只认识 config_version ≤ 2）加载 T1042 的 v3 配置")
	platformCap := 2
	var tmpCfg kv
	var tmpVer int
	err = conn.QueryRow(ctx, `SELECT config, config_version FROM tenant_config WHERE tenant_id='T1042' AND config_version <= $1`, platformCap).Scan(&tmpCfg, &tmpVer)
	if errors.Is(err, pgx.ErrNoRows) {
		cur, curVer := currentConfig(ctx, conn, "T1042")
		fmt.Printf("   拒绝加载: 平台上限 config_version ≤ %d，T1042 是 v%d → 返回错误、租户留在旧平台（当前 region=%v）\n",
			platformCap, curVer, cur["region"])
	} else {
		must(err)
	}
	fmt.Println()

	fmt.Println("⑤ 变更与回滚（回滚不删历史，用旧 revision 生成新 revision）")
	rev, err := updateConfig(ctx, conn, "T1042", "bob", "压测调高超时", "CHG-2026-1202", func(c kv) {
		c["timeout_s"] = float64(120)
	})
	must(err)
	cfg, _ = currentConfig(ctx, conn, "T1042")
	fmt.Printf("   变更 timeout_s 45 → 120: 追加 revision=%d，当前 timeout_s=%v\n", rev, cfg["timeout_s"])

	rbRev, err := rollback(ctx, conn, "T1042", 2, "bob", "超时引起投诉，回滚", "CHG-2026-1203")
	must(err)
	cfg, _ = currentConfig(ctx, conn, "T1042")
	fmt.Printf("   回滚到 revision 2: 追加 revision=%d（未删除任何历史），当前 timeout_s=%v，revision 总数 %d\n",
		rbRev, cfg["timeout_s"], countRevisions(ctx, conn, "T1042"))
	fmt.Println()

	fmt.Println("⑥ 审计：修订表只追加（谁 / 何时 / 哪项 / 从什么改成什么 / 为什么 / 审批单号）")
	rows, err := conn.Query(ctx, `SELECT revision, config_version, config->>'timeout_s',
		to_char(created_at, 'HH24:MI:SS'), actor, reason, approval_no
		FROM config_revision WHERE tenant_id='T1042' ORDER BY revision`)
	must(err)
	fmt.Println("   rev  cfg_ver  timeout_s  time      actor  reason              approval_no")
	for rows.Next() {
		var r, cv int
		var ts, tsStr, actor, reason, approval string
		must(rows.Scan(&r, &cv, &ts, &tsStr, &actor, &reason, &approval))
		fmt.Printf("   %-4d %-8d %-10s %-9s %-6s %-19s %s\n", r, cv, ts, tsStr, actor, reason, approval)
	}
	rows.Close()

	_, err = conn.Exec(ctx, `UPDATE config_revision SET reason='篡改' WHERE tenant_id='T1042' AND revision=1`)
	printDBError("拒绝改写历史修订", err)
	fmt.Println("完成")
}
