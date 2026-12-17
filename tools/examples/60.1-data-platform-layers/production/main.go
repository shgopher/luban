package main

import (
	"context"
	"database/sql"
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
)

// 层级序号：数字越小越靠上游；APP 是终端，只能被消费。
var rank = map[string]int{"ODS": 0, "DWD": 1, "DWS": 2, "ADS": 3, "APP": 4}

type dataset struct {
	name, layer, owner, class, ticket, until string
	sla, keep                               int
}

type pipeline struct {
	name, owner, out string
	in               []string
}

func main() {
	warnOnly := flag.Bool("warn-only", false, "只告警不阻断（灰度期用）")
	dsn := flag.String("dsn", os.Getenv("DATABASE_URL"), "PostgreSQL 连接串")
	flag.Parse()
	if *dsn == "" {
		fmt.Fprintln(os.Stderr, "[E] 缺少 -dsn 或环境变量 DATABASE_URL")
		os.Exit(2)
	}

	db, err := sql.Open("pgx", *dsn)
	if err == nil {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		err = db.PingContext(ctx)
		cancel()
	}
	if err != nil { // 控制面不可达时失败关闭：宁可挡住 CI，也不假装通过
		fmt.Fprintf(os.Stderr, "[E] 读取元数据库失败：%v\n", err)
		fmt.Fprintln(os.Stderr, "结论：门禁失败关闭（exit 2），不静默放行")
		os.Exit(2)
	}
	defer db.Close()

	datasets, today, err := loadDatasets(db)
	if err != nil {
		fmt.Fprintf(os.Stderr, "[E] 查询 datasets 失败：%v\n", err)
		os.Exit(2)
	}
	pipelines, err := loadPipelines(db)
	if err != nil {
		fmt.Fprintf(os.Stderr, "[E] 查询 pipelines 失败：%v\n", err)
		os.Exit(2)
	}

	var errs, warns []string
	for _, p := range pipelines {
		if p.owner == "" {
			warns = append(warns, "[W] 任务 "+p.name+" 没有 owner")
		}
		out, ok := datasets[p.out]
		if !ok {
			errs = append(errs, "[R0] 输出数据集未登记："+p.out)
			continue
		}
		for _, src := range p.in {
			s, ok := datasets[src]
			if !ok {
				errs = append(errs, "[R0] 输入数据集未登记："+src)
				continue
			}
			if rank[s.layer] > rank[out.layer] { // R1
				errs = append(errs, fmt.Sprintf("[R1] %s: %s(%s) -> %s(%s) 反向依赖", p.name, src, s.layer, p.out, out.layer))
			}
			if s.layer == "ODS" && (out.layer == "DWS" || out.layer == "ADS") { // R2
				switch {
				case out.ticket == "":
					errs = append(errs, fmt.Sprintf("[R2] %s: ODS 跳过 DWD 直写 %s（无例外工单）", p.name, out.layer))
				case out.until == "":
					errs = append(errs, fmt.Sprintf("[R2] %s: 例外工单 %s 没有到期日", p.name, out.ticket))
				case out.until < today:
					errs = append(errs, fmt.Sprintf("[R2] %s: 例外工单 %s 已于 %s 到期", p.name, out.ticket, out.until))
				}
			}
			if s.layer == "APP" { // R4
				errs = append(errs, fmt.Sprintf("[R4] %s: APP 数据集 %s 被当作输入", p.name, src))
			}
		}
	}
	for _, d := range datasets { // R3
		var miss []string
		if d.owner == "" {
			miss = append(miss, "owner")
		}
		if d.sla <= 0 {
			miss = append(miss, "SLA")
		}
		if d.class == "" {
			miss = append(miss, "分级")
		}
		if d.keep <= 0 {
			miss = append(miss, "留存期")
		}
		if len(miss) > 0 {
			errs = append(errs, fmt.Sprintf("[R3] %s(%s) 缺：%s", d.name, d.layer, strings.Join(miss, ", ")))
		}
	}

	score := 100 - 4*len(errs) - 2*len(warns)
	if score < 0 {
		score = 0
	}
	fmt.Printf("数据集 %d 个，任务 %d 个，检查项 %d 条\n", len(datasets), len(pipelines), len(datasets)*4+len(pipelines))
	fmt.Printf("硬错误 %d 条，告警 %d 条，平台分层健康分 %d\n", len(errs), len(warns), score)
	for _, e := range errs {
		fmt.Println("  ✗", e)
	}
	for _, w := range warns {
		fmt.Println("  ⚠", w)
	}
	if len(errs) > 0 && !*warnOnly {
		fmt.Println("\n结论：门禁阻断（exit 1），请先修违规或走带到期日的例外工单")
		os.Exit(1)
	}
	if len(errs) > 0 {
		fmt.Println("\n结论：仅告警不阻断（--warn-only），灰度期用于收集存量清单")
		return
	}
	fmt.Println("\n结论：通过（exit 0）")
}

func loadDatasets(db *sql.DB) (map[string]dataset, string, error) {
	var today string
	if err := db.QueryRow("SELECT current_date::text").Scan(&today); err != nil {
		return nil, "", err
	}
	rows, err := db.Query(`SELECT name, layer, owner, sla_minutes, classification, retention_days,
		exception_ticket, COALESCE(exception_until::text, '') FROM datasets ORDER BY name`)
	if err != nil {
		return nil, "", err
	}
	defer rows.Close()
	out := map[string]dataset{}
	for rows.Next() {
		var d dataset
		if err := rows.Scan(&d.name, &d.layer, &d.owner, &d.sla, &d.class, &d.keep, &d.ticket, &d.until); err != nil {
			return nil, "", err
		}
		out[d.name] = d
	}
	return out, today, rows.Err()
}

func loadPipelines(db *sql.DB) ([]pipeline, error) {
	rows, err := db.Query(`SELECT p.name, p.owner, p.output_dataset,
		COALESCE(string_agg(i.dataset, ',' ORDER BY i.dataset), '')
		FROM pipelines p LEFT JOIN pipeline_inputs i ON i.pipeline = p.name
		GROUP BY p.name, p.owner, p.output_dataset ORDER BY p.name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []pipeline
	for rows.Next() {
		var p pipeline
		var in string
		if err := rows.Scan(&p.name, &p.owner, &p.out, &in); err != nil {
			return nil, err
		}
		if in != "" {
			p.in = strings.Split(in, ",")
		}
		out = append(out, p)
	}
	return out, rows.Err()
}