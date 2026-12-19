// 72.4 多地域部署与就近接入 · 全球账号与区域归属增补 · 原理版：纯 Go 标准库。
package main

import "fmt"

type account struct {
	id            string
	homeRegion    string // 账号归属地：数据只写在这里
	generation    int    // 归属代次：每次迁移 +1，用来挡旧缓存
	writeFrozen   bool   // 迁移期间冻结写入
	writesInNew   int    // 迁移后新区域写入次数，决定能否回滚
	moveState     string // idle / copying / verified / done / rolled_back / aborted
	moveTo        string
	moveFrom      string
	rowsExpected  int
	rowsCopied    int
	checksumMatch bool
}

func newAccount(id, region string) *account {
	return &account{id: id, homeRegion: region, generation: 1, moveState: "idle"}
}

// routeLogin：登录请求一律回账号的 home region；客户端缓存带 generation，过期就拒绝。
func (a *account) routeLogin(clientGen int) (string, error) {
	if clientGen != 0 && clientGen < a.generation {
		return "", fmt.Errorf("stale generation: 客户端 gen=%d 已是旧值，当前 %d", clientGen, a.generation)
	}
	return a.homeRegion, nil
}

// authorizeRegion：账号只能读自己 home region 的资源（跨区共享数据除外，示例不演示）。
func (a *account) authorizeRegion(resourceRegion string) error {
	if resourceRegion != a.homeRegion {
		return fmt.Errorf("区域权限拒绝: 账号 %s 归属 %s，不能访问 %s 资源", a.id, a.homeRegion, resourceRegion)
	}
	return nil
}

func (a *account) write() error {
	if a.writeFrozen {
		return fmt.Errorf("迁移冻结期间拒绝写: 账号 %s", a.id)
	}
	if a.moveState == "done" {
		a.writesInNew++
	}
	return nil
}

func (a *account) beginMove(to string, rows int) {
	a.moveState, a.moveFrom, a.moveTo = "copying", a.homeRegion, to
	a.rowsExpected, a.rowsCopied, a.checksumMatch = rows, 0, false
	a.writeFrozen = true
}

func (a *account) verifyCopy(rows int, checksumOK bool) error {
	if rows != a.rowsExpected || !checksumOK {
		a.moveState, a.writeFrozen = "aborted", false
		return fmt.Errorf("复制校验失败: 行数 %d/%d checksumOK=%v，保持原归属 %s", rows, a.rowsExpected, checksumOK, a.homeRegion)
	}
	a.rowsCopied, a.checksumMatch, a.moveState = rows, true, "verified"
	return nil
}

func (a *account) cutover() error {
	if a.moveState != "verified" {
		return fmt.Errorf("不能切换: 当前 moveState=%s", a.moveState)
	}
	a.homeRegion, a.generation, a.moveState, a.writeFrozen = a.moveTo, a.generation+1, "done", false
	a.writesInNew = 0
	return nil
}

// rollbackMove：只有 done 且新区域尚无写入时才允许回滚，回滚也 +1 代次挡住中间缓存。
func (a *account) rollbackMove() error {
	if a.moveState != "done" {
		return fmt.Errorf("不能回滚: 当前 moveState=%s", a.moveState)
	}
	if a.writesInNew > 0 {
		return fmt.Errorf("不能回滚: 新区域已有 %d 次写入，只能向前修", a.writesInNew)
	}
	a.homeRegion, a.generation, a.moveState = a.moveFrom, a.generation+1, "rolled_back"
	return nil
}

func main() {
	a := newAccount("A-EU", "eu")
	fmt.Println("== 1. 登录路由：从美国登录，仍回 home=eu ==")
	r, _ := a.routeLogin(0)
	fmt.Printf("  客户端在 us 登录 → 路由到 %s（就近不等于归属）\n", r)

	fmt.Println("== 2. 区域权限：EU 账号读 US 资源被拒 ==")
	if err := a.authorizeRegion("us"); err != nil {
		fmt.Println("  ", err)
	}
	fmt.Println("  读 eu 资源：", a.authorizeRegion("eu"))

	fmt.Println("== 3. 迁移校验失败保持原归属 ==")
	a.beginMove("us", 1200)
	fmt.Println("  冻结期写：", a.write())
	fmt.Println("  校验 1198 行：", a.verifyCopy(1198, true))
	a.beginMove("us", 1200)
	fmt.Println("  重跑复制并校验 1200 行：", a.verifyCopy(1200, true))

	fmt.Println("== 4. 切换 + 挡旧缓存 + 可回滚 ==")
	fmt.Println("  cutover：", a.cutover())
	fmt.Printf("  当前 home=%s gen=%d\n", a.homeRegion, a.generation)
	_, err := a.routeLogin(1)
	fmt.Println("  旧缓存 gen=1：", err)
	r, _ = a.routeLogin(2)
	fmt.Printf("  新缓存 gen=2：路由到 %s\n", r)
	fmt.Println("  rollback：", a.rollbackMove())
	r, _ = a.routeLogin(3)
	fmt.Printf("  回滚后 home=%s gen=%d（先前 role=%s）\n", a.homeRegion, a.generation, r)

	fmt.Println("== 5. 新区域写入后不可回滚 ==")
	a.beginMove("us", 1200)
	_ = a.verifyCopy(1200, true)
	_ = a.cutover()
	_ = a.write()
	fmt.Println("  新区域写 1 次后 rollback：", a.rollbackMove())
	fmt.Printf("  最终 home=%s gen=%d\n", a.homeRegion, a.generation)
}
