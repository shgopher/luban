// 原理版：四层放在一个文件里，只看「谁认识谁」，不引入 HTTP / 数据库。
// 跑法：cd tools/examples/26.1-layered-architecture && go run ./principle
package main

import (
	"errors"
	"fmt"
	"sort"
)

// ① 基础设施层：只有这里认识存储。map 是内存里的“表”，不是数据库。
type orderRow struct {
	ID      string
	UserID  string
	Amount  int64 // 原价，单位分
	Payable int64 // 应付，单位分
	Status  string
}

type orderDAO struct{ rows map[string]orderRow }

func newOrderDAO() *orderDAO { return &orderDAO{rows: map[string]orderRow{}} }

func (d *orderDAO) Insert(r orderRow) error {
	if _, ok := d.rows[r.ID]; ok {
		return fmt.Errorf("订单 %s 已存在", r.ID)
	}
	d.rows[r.ID] = r
	return nil
}

func (d *orderDAO) FindByID(id string) (orderRow, error) {
	r, ok := d.rows[id]
	if !ok {
		return orderRow{}, fmt.Errorf("订单 %s 不存在", id)
	}
	return r, nil
}

func (d *orderDAO) List() []orderRow {
	ids := make([]string, 0, len(d.rows))
	for id := range d.rows {
		ids = append(ids, id)
	}
	sort.Strings(ids) // 固定顺序，输出才能逐字对拍
	out := make([]orderRow, 0, len(ids))
	for _, id := range ids {
		out = append(out, d.rows[id])
	}
	return out
}

// ② 领域层：纯业务规则。不 import DAO、不 import fmt 以外的任何技术包。
// 会员等级 3 打 85 折，2 打 92 折，其余原价。
func payable(amount int64, level int) int64 {
	switch level {
	case 3:
		return amount * 85 / 100
	case 2:
		return amount * 92 / 100
	default:
		return amount
	}
}

// ③ 应用层：编排一次用例。注意这里直接认识 *orderDAO——这正是后面要修的病。
type orderApp struct {
	dao *orderDAO
	seq int
}

func newOrderApp(dao *orderDAO) *orderApp { return &orderApp{dao: dao} }

func (a *orderApp) Create(userID string, amount int64, level int) (orderRow, error) {
	if amount <= 0 {
		return orderRow{}, errors.New("金额必须大于 0")
	}
	a.seq++
	r := orderRow{
		ID:      fmt.Sprintf("O%d", a.seq),
		UserID:  userID,
		Amount:  amount,
		Payable: payable(amount, level), // 规则来自领域层
		Status:  "CREATED",
	}
	if err := a.dao.Insert(r); err != nil {
		return orderRow{}, err
	}
	return r, nil
}

func (a *orderApp) List() []orderRow { return a.dao.List() }

// ④ 表现层：只做协议转换，把结构体拼成给人看的字符串。
type createReq struct {
	UserID string
	Amount int64
	Level  int
}

func handleCreate(app *orderApp, req createReq) (string, error) {
	r, err := app.Create(req.UserID, req.Amount, req.Level)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%s 应付 %d 分（原价 %d 分）", r.ID, r.Payable, r.Amount), nil
}

func main() {
	dao := newOrderDAO()
	app := newOrderApp(dao)

	for _, req := range []createReq{
		{UserID: "U1", Amount: 10000, Level: 3},
		{UserID: "U1", Amount: 19900, Level: 2},
		{UserID: "U2", Amount: 500, Level: 1},
		{UserID: "U2", Amount: 0, Level: 1},
	} {
		out, err := handleCreate(app, req)
		if err != nil {
			fmt.Printf("创建失败：%v\n", err)
			continue
		}
		fmt.Printf("创建成功：%s\n", out)
	}
	fmt.Printf("当前共 %d 单\n", len(app.List()))
}
