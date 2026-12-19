package main

import (
	"database/sql"
	"flag"
	"fmt"
	"os"
	"sort"
	"strings"
	"time"

	_ "github.com/lib/pq"
)

type Txn struct {
	No, Status, Orig string
	Amt              int64
}

type ChannelBill struct {
	No, Status string
	Amt        int64
}

type Entry struct {
	Acct string
	Dir  string // D=借，C=贷
	Amt  int64
}

type VoucherPlan struct {
	No, BizKey, Cause, Origin, TradeNo string
	Entries                            []Entry
}

type TaskPlan struct {
	ID, BizKey, TradeNo, Kind string
	Amt                       int64
	Owner, Due                string
}

type Plan struct {
	Matched, ItemDiffs, GLDiffs int
	Vouchers                    []VoucherPlan
	Tasks                       []TaskPlan
}

func yuan(v int64) string { return fmt.Sprintf("%.2f", float64(v)/100) }

func buildPlan(db *sql.DB, window string) (*Plan, error) {
	days, err := time.Parse("2006-01-02", window)
	if err != nil {
		return nil, fmt.Errorf("bad window %q: %w", window, err)
	}
	due := days.AddDate(0, 0, 1).Format("2006-01-02")
	p := &Plan{}

	prows, err := db.Query(`SELECT trade_no, amount_cents, status, original_voucher FROM platform_txn ORDER BY trade_no`)
	if err != nil {
		return nil, err
	}
	var platform []Txn
	for prows.Next() {
		var t Txn
		if err := prows.Scan(&t.No, &t.Amt, &t.Status, &t.Orig); err != nil {
			prows.Close()
			return nil, err
		}
		platform = append(platform, t)
	}
	if err := prows.Err(); err != nil {
		prows.Close()
		return nil, err
	}
	prows.Close()

	crows, err := db.Query(`SELECT trade_no, amount_cents, status FROM channel_bill ORDER BY trade_no`)
	if err != nil {
		return nil, err
	}
	channel := map[string]ChannelBill{}
	var channelOrder []string
	for crows.Next() {
		var c ChannelBill
		if err := crows.Scan(&c.No, &c.Amt, &c.Status); err != nil {
			crows.Close()
			return nil, err
		}
		channel[c.No] = c
		channelOrder = append(channelOrder, c.No)
	}
	if err := crows.Err(); err != nil {
		crows.Close()
		return nil, err
	}
	crows.Close()
	sort.Strings(channelOrder)

	seen := map[string]bool{}
	for _, in := range platform {
		seen[in.No] = true
		c, ok := channel[in.No]
		if !ok {
			p.ItemDiffs++
			p.Tasks = append(p.Tasks, TaskPlan{
				ID: "TASK-" + in.No, BizKey: in.No + ":SHORT_CHECK", TradeNo: in.No,
				Kind: "SHORT_CHECK", Amt: in.Amt, Owner: "clearing-oncall", Due: due,
			})
			continue
		}
		if in.Amt != c.Amt {
			p.ItemDiffs++
			diff := in.Amt - c.Amt
			dr, cr, cause := "2001", "1002", "AMT_OVER"
			if diff < 0 {
				diff = -diff
				dr, cr, cause = "1002", "2001", "AMT_UNDER"
			}
			p.Vouchers = append(p.Vouchers, VoucherPlan{
				No: "CZ-" + in.No + "-AMT", BizKey: in.No + ":" + cause, Cause: cause,
				Origin: in.Orig, TradeNo: in.No,
				Entries: []Entry{{dr, "D", diff}, {cr, "C", diff}},
			})
			continue
		}
		if in.Status != c.Status {
			if in.Status != "SUCCESS" || c.Status != "REFUND" {
				return nil, fmt.Errorf("%s unsupported status pair %s/%s; stop for manual review", in.No, in.Status, c.Status)
			}
			p.ItemDiffs++
			p.Vouchers = append(p.Vouchers, VoucherPlan{
				No: "CZ-" + in.No + "-STATUS", BizKey: in.No + ":STATUS_REFUND", Cause: "STATUS_REFUND",
				Origin: in.Orig, TradeNo: in.No,
				Entries: []Entry{{"2001", "D", in.Amt}, {"1002", "C", in.Amt}},
			})
			continue
		}
		p.Matched++
	}
	for _, no := range channelOrder {
		if seen[no] {
			continue
		}
		c := channel[no]
		p.ItemDiffs++
		p.Vouchers = append(p.Vouchers, VoucherPlan{
			No: "CZ-" + c.No + "-LONG", BizKey: c.No + ":LONG_MISSING", Cause: "LONG_MISSING",
			TradeNo: c.No,
			Entries: []Entry{{"1002", "D", c.Amt}, {"2002", "C", c.Amt}},
		})
	}

	grows, err := db.Query(`SELECT account_code, gl_balance_cents, detail_sum_cents
		FROM gl_check WHERE biz_date = $1 ORDER BY account_code`, window)
	if err != nil {
		return nil, err
	}
	defer grows.Close()
	for grows.Next() {
		var acct string
		var gl, detail int64
		if err := grows.Scan(&acct, &gl, &detail); err != nil {
			return nil, err
		}
		diff := gl - detail
		if diff == 0 {
			continue
		}
		p.GLDiffs++
		dr, cr := acct, "5002"
		if diff < 0 {
			diff = -diff
			dr, cr = "5002", acct
		}
		p.Vouchers = append(p.Vouchers, VoucherPlan{
			No: "CZ-GL" + acct, BizKey: "GL:" + acct + ":" + window, Cause: "GL_SUBLEDGER_DIFF",
			Origin: "GL-" + acct + "-" + window, TradeNo: acct,
			Entries: []Entry{{dr, "D", diff}, {cr, "C", diff}},
		})
		p.Tasks = append(p.Tasks, TaskPlan{
			ID: "TASK-GL" + acct, BizKey: "GL-TASK:" + acct + ":" + window, TradeNo: acct,
			Kind: "GL_DIFF", Amt: diff, Owner: "finance-ops", Due: due,
		})
	}
	return p, grows.Err()
}

func printPlan(p *Plan) {
	fmt.Println("== 逐笔与总分比对计划 ==")
	fmt.Printf("逐笔：一致 %d，差异 %d；总分差异 %d\n", p.Matched, p.ItemDiffs, p.GLDiffs)
	for _, v := range p.Vouchers {
		var parts []string
		for _, e := range v.Entries {
			side := "借"
			if e.Dir == "C" {
				side = "贷"
			}
			parts = append(parts, fmt.Sprintf("%s %s %s", side, e.Acct, yuan(e.Amt)))
		}
		fmt.Printf("  %-16s %-16s %s\n", v.No, v.Cause, strings.Join(parts, "；"))
	}
	for _, t := range p.Tasks {
		fmt.Printf("  %-16s %-16s %s 元，责任人 %s，到期 %s\n", t.ID, t.Kind, yuan(t.Amt), t.Owner, t.Due)
	}
}

func exists(tx *sql.Tx, table, bizKey string) (bool, error) {
	var ok bool
	err := tx.QueryRow(`SELECT EXISTS(SELECT 1 FROM `+table+` WHERE biz_key = $1)`, bizKey).Scan(&ok)
	return ok, err
}

func apply(db *sql.DB, p *Plan, window string, dryRun bool) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	var newV, oldV, newT, oldT int
	for _, v := range p.Vouchers {
		var dr, cr int64
		for _, e := range v.Entries {
			if e.Dir == "D" {
				dr += e.Amt
			} else {
				cr += e.Amt
			}
		}
		if dr != cr {
			return fmt.Errorf("voucher %s unbalanced before insert: debit=%d credit=%d", v.No, dr, cr)
		}
		if dryRun {
			ok, err := exists(tx, "voucher", v.BizKey)
			if err != nil {
				return err
			}
			if ok {
				oldV++
			} else {
				newV++
			}
			continue
		}
		res, err := tx.Exec(`INSERT INTO voucher(voucher_no, biz_key, cause_code, origin_voucher, trade_no)
			VALUES($1,$2,$3,NULLIF($4,''),$5) ON CONFLICT (biz_key) DO NOTHING`,
			v.No, v.BizKey, v.Cause, v.Origin, v.TradeNo)
		if err != nil {
			return err
		}
		n, _ := res.RowsAffected()
		if n == 0 {
			oldV++
			continue
		}
		newV++
		for i, e := range v.Entries {
			if _, err := tx.Exec(`INSERT INTO voucher_entry(voucher_no, line_no, account_code, direction, amount_cents)
				VALUES($1,$2,$3,$4,$5)`, v.No, i+1, e.Acct, e.Dir, e.Amt); err != nil {
				return err
			}
		}
	}
	for _, t := range p.Tasks {
		if dryRun {
			ok, err := exists(tx, "suspense_task", t.BizKey)
			if err != nil {
				return err
			}
			if ok {
				oldT++
			} else {
				newT++
			}
			continue
		}
		res, err := tx.Exec(`INSERT INTO suspense_task(task_id, biz_key, trade_no, kind, amount_cents, owner, due_date)
			VALUES($1,$2,$3,$4,$5,$6,$7) ON CONFLICT (biz_key) DO NOTHING`,
			t.ID, t.BizKey, t.TradeNo, t.Kind, t.Amt, t.Owner, t.Due)
		if err != nil {
			return err
		}
		n, _ := res.RowsAffected()
		if n == 0 {
			oldT++
		} else {
			newT++
		}
	}

	if dryRun {
		fmt.Printf("DRY-RUN：计划新增凭证 %d（已存在 %d），计划新增工单 %d（已存在 %d）；未写库\n",
			newV, oldV, newT, oldT)
		return tx.Rollback()
	}

	var balance int64
	if err := tx.QueryRow(`SELECT COALESCE(SUM(CASE WHEN direction='D' THEN amount_cents ELSE -amount_cents END),0)
		FROM voucher_entry`).Scan(&balance); err != nil {
		return err
	}
	if balance != 0 {
		return fmt.Errorf("database voucher balance is %d, rollback", balance)
	}
	if _, err := tx.Exec(`INSERT INTO recon_run(window_date, matched_cnt, diff_cnt, new_voucher_cnt,
		existing_voucher_cnt, new_task_cnt, existing_task_cnt, dry_run)
		VALUES($1,$2,$3,$4,$5,$6,$7,false)`,
		window, p.Matched, p.ItemDiffs+p.GLDiffs, newV, oldV, newT, oldT); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	fmt.Printf("本次运行：新增凭证 %d，已存在 %d；新增工单 %d，已存在 %d\n", newV, oldV, newT, oldT)
	return nil
}

func printState(db *sql.DB) error {
	var vouchers, entries, tasks, runs int
	var debit, credit int64
	if err := db.QueryRow(`SELECT count(*) FROM voucher`).Scan(&vouchers); err != nil {
		return err
	}
	if err := db.QueryRow(`SELECT count(*) FROM voucher_entry`).Scan(&entries); err != nil {
		return err
	}
	if err := db.QueryRow(`SELECT count(*) FROM suspense_task`).Scan(&tasks); err != nil {
		return err
	}
	if err := db.QueryRow(`SELECT count(*) FROM recon_run`).Scan(&runs); err != nil {
		return err
	}
	if err := db.QueryRow(`SELECT COALESCE(SUM(CASE WHEN direction='D' THEN amount_cents ELSE 0 END),0),
		COALESCE(SUM(CASE WHEN direction='C' THEN amount_cents ELSE 0 END),0) FROM voucher_entry`).
		Scan(&debit, &credit); err != nil {
		return err
	}
	fmt.Printf("库内状态：voucher=%d voucher_entry=%d suspense_task=%d recon_run=%d\n", vouchers, entries, tasks, runs)
	fmt.Printf("借贷校验：借 %s = 贷 %s → 差异 %s\n", yuan(debit), yuan(credit), yuan(debit-credit))

	rows, err := db.Query(`SELECT v.voucher_no, v.cause_code, COALESCE(v.origin_voucher,'-'),
		e.line_no, e.account_code, e.direction, e.amount_cents
		FROM voucher v JOIN voucher_entry e ON e.voucher_no=v.voucher_no
		ORDER BY v.voucher_no, e.line_no`)
	if err != nil {
		return err
	}
	defer rows.Close()
	var last string
	for rows.Next() {
		var vno, causeS, originS, acct string
		var dir string
		var amt int64
		var lineNo int
		if err := rows.Scan(&vno, &causeS, &originS, &lineNo, &acct, &dir, &amt); err != nil {
			return err
		}
		if vno != last {
			fmt.Printf("  %s %-16s 原凭证 %s\n", vno, causeS, originS)
			last = vno
		}
		side := "借"
		if dir == "C" {
			side = "贷"
		}
		fmt.Printf("    %s %s %s\n", side, acct, yuan(amt))
	}
	return rows.Err()
}

func main() {
	window := flag.String("window", "2026-12-17", "对账业务日期，格式 2006-01-02")
	flag.Parse()
	dsn := os.Getenv("PG_DSN")
	if dsn == "" {
		dsn = "postgres://postgres:recon123@127.0.0.1:15432/ledger?sslmode=disable"
	}
	dryRun := os.Getenv("DRY_RUN") == "1"

	db, err := sql.Open("postgres", dsn)
	if err != nil {
		fmt.Println("open:", err)
		os.Exit(1)
	}
	defer db.Close()
	if err := db.Ping(); err != nil {
		fmt.Println("ping:", err)
		os.Exit(1)
	}

	p, err := buildPlan(db, *window)
	if err != nil {
		fmt.Println("plan:", err)
		os.Exit(1)
	}
	printPlan(p)
	fmt.Println()
	if err := apply(db, p, *window, dryRun); err != nil {
		fmt.Println("apply:", err)
		os.Exit(1)
	}
	fmt.Println()
	if err := printState(db); err != nil {
		fmt.Println("state:", err)
		os.Exit(1)
	}
}