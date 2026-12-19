// 生产版：MySQL 8.4.3 + GORM，把差异写进挂账池 recon_diff，重复跑不重复挂账。
package main

import (
	"flag"
	"fmt"
	"log"
	"os"
	"sort"
	"time"

	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"gorm.io/gorm/logger"
)

type Ledger struct {
	TradeNo string `gorm:"primaryKey;column:trade_no"`
	Status  string `gorm:"column:status"`
	Amt     int64  `gorm:"column:amt_cents"`
	BizDate string `gorm:"column:biz_date"`
}

func (Ledger) TableName() string { return "ledger" }

type ChannelBill struct {
	TradeNo  string `gorm:"primaryKey;column:trade_no"`
	Status   string `gorm:"column:status"`
	Amt      int64  `gorm:"column:amt_cents"`
	BillDate string `gorm:"column:bill_date"`
	PaidAt   string `gorm:"column:paid_at"`
}

func (ChannelBill) TableName() string { return "channel_bill" }

type ReconDiff struct {
	ID        uint   `gorm:"primaryKey"`
	TradeNo   string `gorm:"column:trade_no;uniqueIndex:uk_trade_type"`
	DiffType  string `gorm:"column:diff_type;uniqueIndex:uk_trade_type"`
	Detail    string `gorm:"column:detail"`
	Action    string `gorm:"column:action"`
	Status    string `gorm:"column:status"`
	FirstSeen string `gorm:"column:first_seen"`
	LastSeen  string `gorm:"column:last_seen"`
}

func (ReconDiff) TableName() string { return "recon_diff" }

type ReconRun struct {
	ID         uint   `gorm:"primaryKey"`
	Window     string `gorm:"column:window_date"`
	Matched    int    `gorm:"column:matched_cnt"`
	Long       int    `gorm:"column:long_cnt"`
	Short      int    `gorm:"column:short_cnt"`
	AmtDiff    int    `gorm:"column:amt_cnt"`
	StatusDiff int    `gorm:"column:status_cnt"`
	TimeDiff   int    `gorm:"column:time_diff_cnt"`
	NewTickets int    `gorm:"column:new_cnt"`
	RanAt      string `gorm:"column:ran_at"`
}

func (ReconRun) TableName() string { return "recon_run" }

type diff struct {
	tradeNo, typ, detail, action string
}

func main() {
	window := flag.String("window", "2026-12-17", "对账窗口（T 日，格式 2006-01-02）")
	flag.Parse()

	dsn := os.Getenv("DSN")
	if dsn == "" {
		dsn = "root:recon123@tcp(127.0.0.1:13306)/ledger?charset=utf8mb4&loc=Local"
	}
	db, err := gorm.Open(mysql.Open(dsn), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		log.Fatalf("连接 MySQL 失败：%v", err)
	}
	dryRun := os.Getenv("RECON_DRY_RUN") == "1"

	var ledger []Ledger
	var bills []ChannelBill
	if err := db.Find(&ledger).Error; err != nil {
		log.Fatal(err)
	}
	if err := db.Find(&bills).Error; err != nil {
		log.Fatal(err)
	}
	lmap := map[string]Ledger{}
	for _, l := range ledger {
		lmap[l.TradeNo] = l
	}
	cmap := map[string]ChannelBill{}
	for _, c := range bills {
		cmap[c.TradeNo] = c
	}
	ids := []string{}
	for id := range lmap {
		ids = append(ids, id)
	}
	for id := range cmap {
		if _, ok := lmap[id]; !ok {
			ids = append(ids, id)
		}
	}
	sort.Strings(ids)

	var matched, longN, shortN, amtN, statusN, timeN int
	var diffs []diff
	for _, id := range ids {
		l, inL := lmap[id]
		c, inC := cmap[id]
		switch {
		case inL && inC && l.Amt != c.Amt:
			amtN++
			d := diff{id, "金额不一致", fmt.Sprintf("平台=%d 渠道=%d 分", l.Amt, c.Amt), "核查计费规则；差异入损溢"}
			fmt.Printf("%s %s：%s → 挂账，处置：%s\n", id, d.typ, d.detail, d.action)
			diffs = append(diffs, d)
		case inL && inC && l.Status != c.Status:
			statusN++
			d := diff{id, "状态不一致", fmt.Sprintf("平台=%s 渠道=%s", l.Status, c.Status), "以渠道为准补状态或冲正"}
			fmt.Printf("%s %s：%s → 挂账，处置：%s\n", id, d.typ, d.detail, d.action)
			diffs = append(diffs, d)
		case inL && inC:
			matched++
			if l.BizDate != c.BillDate {
				fmt.Printf("%s 平：跨日已对平（平台 %s，渠道 %s）\n", id, l.BizDate, c.BillDate)
			} else {
				fmt.Printf("%s 平：%s %d 分\n", id, l.Status, l.Amt)
			}
		case inL: // 平台有、渠道无
			shortN++
			d := diff{id, "短款", "平台有、渠道无", "查渠道状态；确认失败则关单"}
			fmt.Printf("%s %s：%s → 挂账，处置：%s\n", id, d.typ, d.detail, d.action)
			diffs = append(diffs, d)
		default: // 渠道有、平台无
			paid, _ := time.Parse("2006-01-02 15:04:05", c.PaidAt)
			cut := time.Date(paid.Year(), paid.Month(), paid.Day(), 0, 0, 0, 0, paid.Location()).AddDate(0, 0, 1)
			if cut.Sub(paid) <= 5*time.Minute {
				timeN++
				fmt.Printf("%s 时间差：渠道 %s 支付，距日切 %s → 不挂账，下一窗口复核\n",
					id, paid.Format("15:04:05"), cut.Sub(paid))
				continue
			}
			longN++
			d := diff{id, "长款", "渠道有、平台无", "按渠道流水补单（先校验金额）"}
			fmt.Printf("%s %s：%s → 挂账，处置：%s\n", id, d.typ, d.detail, d.action)
			diffs = append(diffs, d)
		}
	}
	fmt.Printf("汇总：平=%d 长款=%d 短款=%d 金额不一致=%d 状态不一致=%d 时间差=%d\n",
		matched, longN, shortN, amtN, statusN, timeN)

	var priorRuns int64
	db.Model(&ReconRun{}).Where("window_date = ?", *window).Count(&priorRuns)
	newCnt := 0
	if dryRun {
		for _, d := range diffs {
			var n int64
			db.Model(&ReconDiff{}).Where("trade_no = ? AND diff_type = ?", d.tradeNo, d.typ).Count(&n)
			if n == 0 {
				newCnt++
			}
		}
	} else {
		err = db.Transaction(func(tx *gorm.DB) error {
			for _, d := range diffs {
				var n int64
				if err := tx.Model(&ReconDiff{}).Where("trade_no = ? AND diff_type = ?", d.tradeNo, d.typ).Count(&n).Error; err != nil {
					return err
				}
				if n == 0 {
					newCnt++
				}
				ticket := ReconDiff{TradeNo: d.tradeNo, DiffType: d.typ, Detail: d.detail,
					Action: d.action, Status: "OPEN", FirstSeen: *window, LastSeen: *window}
				// 唯一键 (trade_no, diff_type) + ON DUPLICATE KEY：重复跑只刷新 last_seen，不新增行
				if err := tx.Clauses(clause.OnConflict{
					Columns:   []clause.Column{{Name: "trade_no"}, {Name: "diff_type"}},
					DoUpdates: clause.Assignments(map[string]any{"last_seen": *window, "detail": d.detail}),
				}).Create(&ticket).Error; err != nil {
					return err
				}
			}
			return tx.Create(&ReconRun{Window: *window, Matched: matched, Long: longN, Short: shortN,
				AmtDiff: amtN, StatusDiff: statusN, TimeDiff: timeN, NewTickets: newCnt, RanAt: time.Now().Format("2006-01-02 15:04:05")}).Error
		})
		if err != nil {
			log.Fatalf("对账写库失败，事务已回滚：%v", err)
		}
	}
	var open, closed int64
	db.Model(&ReconDiff{}).Where("status = ?", "OPEN").Count(&open)
	db.Model(&ReconDiff{}).Where("status = ?", "CLOSED").Count(&closed)
	if dryRun {
		fmt.Printf("DRY-RUN：不写库；计划新增挂账 %d 条；挂账池当前 OPEN=%d CLOSED=%d\n", newCnt, open, closed)
		return
	}
	fmt.Printf("挂账池：本次新增 %d 条，已存在 %d 条（OPEN=%d CLOSED=%d）\n", newCnt, len(diffs)-newCnt, open, closed)
	if priorRuns == 0 {
		var prev ReconRun
		if err := db.Where("window_date < ?", *window).Order("id DESC").First(&prev).Error; err == nil && prev.TimeDiff > 0 && timeN == 0 {
			fmt.Printf("时间差核销：上一窗口 %s 有 %d 笔时间差，本窗口已对平\n", prev.Window, prev.TimeDiff)
		}
	}
}
