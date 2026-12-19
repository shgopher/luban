package main

import (
	"database/sql"
	"flag"
	"fmt"
	"os"

	_ "github.com/lib/pq"
)

const tradeDate = "2026-12-18"

type txn struct {
	id, payer, payee string
	amt              int64
}

var seed = []txn{
	{"T01", "A", "B", 12345}, {"T02", "B", "C", 80000},
	{"T03", "C", "A", 250000}, {"T04", "D", "A", 66666},
	{"T05", "A", "D", 999}, {"T06", "B", "A", 1500000},
	{"T07", "C", "D", 43210}, {"T08", "D", "B", 70000},
	{"T09", "A", "C", 550000}, {"T10", "B", "D", 100},
}

func fee(amt int64) int64 { return (amt*6 + 5000) / 10000 }

func yuan(v int64) string { return fmt.Sprintf("%.2f", float64(v)/100) }

func must(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, "错误:", err)
		os.Exit(1)
	}
}

func openDB() *sql.DB {
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		dsn = "postgres://luban:luban@127.0.0.1:5432/luban?sslmode=disable"
	}
	db, err := sql.Open("postgres", dsn)
	must(err)
	must(db.Ping())
	return db
}

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "用法: go run . <accept|clear|settle|rollback|fund|report> ...")
		os.Exit(2)
	}
	db := openDB()
	defer db.Close()
	var err error
	switch os.Args[1] {
	case "accept":
		err = accept(db)
	case "clear":
		err = clearBatch(db, batchArg(os.Args[2:]))
	case "settle":
		err = settle(db, batchArg(os.Args[2:]))
	case "rollback":
		err = rollbackBatch(db, batchArg(os.Args[2:]))
	case "report":
		err = report(db, batchArg(os.Args[2:]))
	case "fund":
		member, add := fundArgs(os.Args[2:])
		err = fund(db, member, add)
	default:
		err = fmt.Errorf("未知子命令 %q", os.Args[1])
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "错误:", err)
		os.Exit(1)
	}
}

func batchArg(args []string) string {
	fs := flag.NewFlagSet("batch", flag.ContinueOnError)
	b := fs.String("batch", "", "清算批次号")
	if err := fs.Parse(args); err != nil {
		must(err)
	}
	if *b == "" {
		must(fmt.Errorf("-batch 必填"))
	}
	return *b
}

func fundArgs(args []string) (string, int64) {
	fs := flag.NewFlagSet("fund", flag.ContinueOnError)
	member := fs.String("member", "", "机构代码")
	add := fs.Int64("add-cents", 0, "新增头寸，单位：分")
	if err := fs.Parse(args); err != nil {
		must(err)
	}
	if *member == "" || *add <= 0 {
		must(fmt.Errorf("-member 必填，-add-cents 必须大于 0"))
	}
	return *member, *add
}

// accept 受理交易：同一个交易号重复提交只记一次。
func accept(db *sql.DB) error {
	inserted := 0
	for _, t := range seed {
		res, err := db.Exec(`INSERT INTO txns(id,payer,payee,amt_cents,fee_cents,trade_date)
			VALUES($1,$2,$3,$4,$5,$6) ON CONFLICT (id) DO NOTHING`,
			t.id, t.payer, t.payee, t.amt, fee(t.amt), tradeDate)
		if err != nil {
			return err
		}
		n, _ := res.RowsAffected()
		inserted += int(n)
	}
	var cnt int
	var amt, feeSum int64
	err := db.QueryRow(`SELECT count(*), COALESCE(sum(amt_cents),0), COALESCE(sum(fee_cents),0)
		FROM txns WHERE trade_date=$1`, tradeDate).Scan(&cnt, &amt, &feeSum)
	if err != nil {
		return err
	}
	fmt.Printf("accept: 新增 %d 笔，当前 %d 笔；金额 %s 元，手续费 %s 元\n",
		inserted, cnt, yuan(amt), yuan(feeSum))
	return nil
}

// clearBatch 生成清算批次：重复执行同一批次不会改变净额，也不会重复生成指令。
func clearBatch(db *sql.DB, batch string) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	var status string
	err = tx.QueryRow(`SELECT status FROM clearing_batches WHERE batch_no=$1 FOR UPDATE`, batch).Scan(&status)
	switch {
	case err == sql.ErrNoRows:
		_, err = tx.Exec(`INSERT INTO clearing_batches(batch_no,trade_date,status) VALUES($1,$2,'computed')`, batch, tradeDate)
	case err != nil:
		return err
	case status == "settled":
		return fmt.Errorf("批次 %s 已结算，禁止重算", batch)
	default:
		_, err = tx.Exec(`UPDATE clearing_batches SET status='computed', trade_date=$2 WHERE batch_no=$1`, batch, tradeDate)
	}
	if err != nil {
		return err
	}
	if _, err = tx.Exec(`DELETE FROM clearing_entries WHERE batch_no=$1`, batch); err != nil {
		return err
	}
	if _, err = tx.Exec(`DELETE FROM settlement_instructions WHERE batch_no=$1`, batch); err != nil {
		return err
	}

	rows, err := tx.Query(`SELECT payer, payee, amt_cents, fee_cents FROM txns WHERE trade_date=$1 ORDER BY id`, tradeDate)
	if err != nil {
		return err
	}
	net := map[string]int64{"A": 0, "B": 0, "C": 0, "D": 0, "CC": 0}
	txnCount := 0
	for rows.Next() {
		var p, q string
		var a, f int64
		if err := rows.Scan(&p, &q, &a, &f); err != nil {
			rows.Close()
			return err
		}
		net[p] -= a + f
		net[q] += a
		net["CC"] += f
		txnCount++
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()
	if txnCount == 0 {
		return fmt.Errorf("交易日 %s 没有待清算交易", tradeDate)
	}
	members := []string{"A", "B", "C", "D", "CC"}
	var sum int64
	for _, m := range members {
		sum += net[m]
	}
	if sum != 0 {
		return fmt.Errorf("清算不守恒：Σ净额=%d", sum)
	}
	for _, m := range members {
		if _, err := tx.Exec(`INSERT INTO clearing_entries(batch_no,member,net_cents) VALUES($1,$2,$3)`, batch, m, net[m]); err != nil {
			return err
		}
	}
	instrCount := 0
	for _, m := range []string{"A", "B", "C", "D"} {
		if net[m] < 0 {
			no := batch + "-PAY-" + m
			if _, err := tx.Exec(`INSERT INTO settlement_instructions(instruction_no,batch_no,payer,payee,amt_cents,status)
				VALUES($1,$2,$3,'CC',$4,'queued')`, no, batch, m, -net[m]); err != nil {
				return err
			}
			instrCount++
		}
	}
	for _, m := range []string{"A", "B", "C", "D"} {
		if net[m] > 0 {
			no := batch + "-RECV-" + m
			if _, err := tx.Exec(`INSERT INTO settlement_instructions(instruction_no,batch_no,payer,payee,amt_cents,status)
				VALUES($1,$2,'CC',$3,$4,'queued')`, no, batch, m, net[m]); err != nil {
				return err
			}
			instrCount++
		}
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	fmt.Printf("clear: 批次 %s status=computed，交易 %d 笔，净额成员 %d 个，Σ净额=%d，划拨指令 %d 笔 queued\n",
		batch, txnCount, len(members), sum, instrCount)
	for _, m := range members {
		fmt.Printf("  %-2s 净额 %12s 元\n", m, yuan(net[m]))
	}
	return nil
}

type inst struct {
	no, payer, payee string
	amt              int64
}

func loadInsts(tx *sql.Tx, batch string, fromCC bool) ([]inst, error) {
	cond := "payer <> 'CC'"
	if fromCC {
		cond = "payer = 'CC'"
	}
	rows, err := tx.Query(`SELECT instruction_no,payer,payee,amt_cents FROM settlement_instructions
		WHERE batch_no=$1 AND status='queued' AND `+cond+` ORDER BY instruction_no`, batch)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []inst
	for rows.Next() {
		var in inst
		if err := rows.Scan(&in.no, &in.payer, &in.payee, &in.amt); err != nil {
			return nil, err
		}
		out = append(out, in)
	}
	return out, rows.Err()
}

// settle 执行结算：所有净付方头寸充足才整批发送，否则一笔都不发。
func settle(db *sql.DB, batch string) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	var status string
	err = tx.QueryRow(`SELECT status FROM clearing_batches WHERE batch_no=$1 FOR UPDATE`, batch).Scan(&status)
	if err == sql.ErrNoRows {
		return fmt.Errorf("批次 %s 不存在，请先 clear", batch)
	}
	if err != nil {
		return err
	}
	if status == "settled" {
		if err := tx.Commit(); err != nil {
			return err
		}
		fmt.Printf("settle: 批次 %s 已是 settled，跳过（幂等）\n", batch)
		return nil
	}
	if status != "computed" {
		return fmt.Errorf("批次 %s 状态为 %s，不能结算", batch, status)
	}

	pos := map[string]int64{}
	rows, err := tx.Query(`SELECT code, position_cents FROM institutions`)
	if err != nil {
		return err
	}
	for rows.Next() {
		var code string
		var p int64
		if err := rows.Scan(&code, &p); err != nil {
			rows.Close()
			return err
		}
		pos[code] = p
	}
	rows.Close()

	payers, err := loadInsts(tx, batch, false)
	if err != nil {
		return err
	}
	insufficient := []inst{}
	for _, in := range payers {
		mark := "✓ 足额"
		if pos[in.payer] < in.amt {
			mark = "✗ 头寸不足，排队"
			insufficient = append(insufficient, in)
		}
		fmt.Printf("  %s 需付 %12s 头寸 %12s %s\n", in.payer, yuan(in.amt), yuan(pos[in.payer]), mark)
	}
	if len(insufficient) > 0 {
		for _, in := range insufficient {
			if _, err := tx.Exec(`INSERT INTO settlement_events(batch_no,instruction_no,event)
				VALUES($1,$2,'blocked_insufficient_position')`, batch, in.no); err != nil {
				return err
			}
		}
		var queued int
		if err := tx.QueryRow(`SELECT count(*) FROM settlement_instructions WHERE batch_no=$1 AND status='queued'`, batch).Scan(&queued); err != nil {
			return err
		}
		if err := tx.Commit(); err != nil {
			return err
		}
		fmt.Printf("settle: 结算中止，0 笔发送，%d 笔指令仍 queued；批次 %s 仍为 computed\n", queued, batch)
		return nil
	}

	for _, in := range payers {
		res, err := tx.Exec(`UPDATE institutions SET position_cents = position_cents - $1
			WHERE code=$2 AND position_cents >= $1`, in.amt, in.payer)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n != 1 {
			return fmt.Errorf("扣减 %s 头寸失败（可能并发扣款）", in.payer)
		}
		if _, err := tx.Exec(`UPDATE institutions SET position_cents = position_cents + $1 WHERE code='CC'`, in.amt); err != nil {
			return err
		}
		if _, err := tx.Exec(`UPDATE settlement_instructions SET status='sent' WHERE instruction_no=$1`, in.no); err != nil {
			return err
		}
		if _, err := tx.Exec(`INSERT INTO settlement_events(batch_no,instruction_no,event) VALUES($1,$2,'sent')`, batch, in.no); err != nil {
			return err
		}
	}

	recvs, err := loadInsts(tx, batch, true)
	if err != nil {
		return err
	}
	for _, in := range recvs {
		var ccPos int64
		if err := tx.QueryRow(`SELECT position_cents FROM institutions WHERE code='CC'`).Scan(&ccPos); err != nil {
			return err
		}
		if ccPos < in.amt {
			return fmt.Errorf("清算机构头寸不足：需 %s 元，只有 %s 元", yuan(in.amt), yuan(ccPos))
		}
		res, err := tx.Exec(`UPDATE institutions SET position_cents = position_cents - $1
			WHERE code='CC' AND position_cents >= $1`, in.amt)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n != 1 {
			return fmt.Errorf("扣减清算机构头寸失败")
		}
		if _, err := tx.Exec(`UPDATE institutions SET position_cents = position_cents + $1 WHERE code=$2`, in.amt, in.payee); err != nil {
			return err
		}
		if _, err := tx.Exec(`UPDATE settlement_instructions SET status='sent' WHERE instruction_no=$1`, in.no); err != nil {
			return err
		}
		if _, err := tx.Exec(`INSERT INTO settlement_events(batch_no,instruction_no,event) VALUES($1,$2,'sent')`, batch, in.no); err != nil {
			return err
		}
	}

	if _, err := tx.Exec(`UPDATE clearing_batches SET status='settled' WHERE batch_no=$1`, batch); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	fmt.Printf("settle: 批次 %s -> settled，发送划拨指令 %d 笔\n", batch, len(payers)+len(recvs))
	return printPositions(db)
}

// rollbackBatch 只能撤回尚未发送任何划拨指令的批次；已动钱只能走冲正。
func rollbackBatch(db *sql.DB, batch string) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	var status string
	err = tx.QueryRow(`SELECT status FROM clearing_batches WHERE batch_no=$1 FOR UPDATE`, batch).Scan(&status)
	if err == sql.ErrNoRows {
		return fmt.Errorf("批次 %s 不存在", batch)
	}
	if err != nil {
		return err
	}
	if status == "settled" {
		var sent int
		if err := tx.QueryRow(`SELECT count(*) FROM settlement_instructions WHERE batch_no=$1 AND status='sent'`, batch).Scan(&sent); err != nil {
			return err
		}
		return fmt.Errorf("拒绝回滚批次 %s：%d 笔划拨指令已发送，资金已动，只能走冲正", batch, sent)
	}
	var entries, insts int
	if err := tx.QueryRow(`SELECT count(*) FROM clearing_entries WHERE batch_no=$1`, batch).Scan(&entries); err != nil {
		return err
	}
	if err := tx.QueryRow(`SELECT count(*) FROM settlement_instructions WHERE batch_no=$1`, batch).Scan(&insts); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM clearing_entries WHERE batch_no=$1`, batch); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM settlement_instructions WHERE batch_no=$1`, batch); err != nil {
		return err
	}
	if _, err := tx.Exec(`UPDATE clearing_batches SET status='cancelled' WHERE batch_no=$1`, batch); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	fmt.Printf("rollback: 批次 %s -> cancelled，删除净额明细 %d 条、队列指令 %d 笔\n", batch, entries, insts)
	return nil
}

func fund(db *sql.DB, member string, add int64) error {
	var newPos int64
	err := db.QueryRow(`UPDATE institutions SET position_cents = position_cents + $1
		WHERE code=$2 RETURNING position_cents`, add, member).Scan(&newPos)
	if err == sql.ErrNoRows {
		return fmt.Errorf("成员 %s 不存在", member)
	}
	if err != nil {
		return err
	}
	fmt.Printf("fund: %s 头寸 %s -> %s 元\n", member, yuan(newPos-add), yuan(newPos))
	return nil
}

func printPositions(db *sql.DB) error {
	rows, err := db.Query(`SELECT code, position_cents FROM institutions ORDER BY code`)
	if err != nil {
		return err
	}
	defer rows.Close()
	fmt.Print("  头寸：")
	for rows.Next() {
		var code string
		var p int64
		if err := rows.Scan(&code, &p); err != nil {
			return err
		}
		fmt.Printf("%s=%s ", code, yuan(p))
	}
	fmt.Println()
	return rows.Err()
}

func report(db *sql.DB, batch string) error {
	var status string
	err := db.QueryRow(`SELECT status FROM clearing_batches WHERE batch_no=$1`, batch).Scan(&status)
	if err == sql.ErrNoRows {
		return fmt.Errorf("批次 %s 不存在", batch)
	}
	if err != nil {
		return err
	}
	fmt.Printf("report: 批次 %s status=%s\n", batch, status)
	rows, err := db.Query(`SELECT member, net_cents FROM clearing_entries WHERE batch_no=$1 ORDER BY member`, batch)
	if err != nil {
		return err
	}
	fmt.Print("  净额：")
	for rows.Next() {
		var m string
		var n int64
		if err := rows.Scan(&m, &n); err != nil {
			rows.Close()
			return err
		}
		fmt.Printf("%s=%s ", m, yuan(n))
	}
	rows.Close()
	fmt.Println()
	rows, err = db.Query(`SELECT instruction_no,payer,payee,amt_cents,status FROM settlement_instructions
		WHERE batch_no=$1 ORDER BY instruction_no`, batch)
	if err != nil {
		return err
	}
	for rows.Next() {
		var no, p, q, s string
		var a int64
		if err := rows.Scan(&no, &p, &q, &a, &s); err != nil {
			rows.Close()
			return err
		}
		fmt.Printf("  指令 %s %s→%s %s 元 %s\n", no, p, q, yuan(a), s)
	}
	rows.Close()
	return printPositions(db)
}