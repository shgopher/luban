// 18.3 原理版：同一条 UPDATE，三种复制日志记什么、重放出什么。
// 纯标准库；go run . 可复现，所有数字来自本程序输出。
package main

import (
	"encoding/json"
	"fmt"
	"math/rand"
)

type order struct {
	ID    int    `json:"id"`
	Status string `json:"status"`
	Score int    `json:"score"` // 由 RAND() 生成，主备环境不同就可能不同
}

type logicalEvent struct {
	Table string         `json:"t"`
	Op    string         `json:"op"`
	PK    int            `json:"pk"`
	Set   map[string]any `json:"set"`
}

// statementReplay 模拟备库重放语句：RAND() 在备库重新求值。
// 用固定种子代表两次不同的执行环境，输出可复现；生产版用真实 MySQL RAND() 坐实。
func statementReplay(seed int64) order {
	r := rand.New(rand.NewSource(seed))
	return order{ID: 42, Status: "closed", Score: r.Intn(100)}
}

// rowReplay 重放行镜像：只把日志里的最终值写回，不再调用函数。
func rowReplay(after order) order { return after }

// logicalReplay 重放逻辑事件：按主键定位，只改事件列出的列。
func logicalReplay(base order, e logicalEvent) order {
	if e.Table == "orders" && e.Op == "u" && e.PK == base.ID {
		if v, ok := e.Set["status"]; ok {
			base.Status = v.(string)
		}
		if v, ok := e.Set["score"]; ok {
			base.Score = v.(int)
		}
	}
	return base
}

func jsonBytes(v any) int {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return len(b)
}

func main() {
	before := order{ID: 42, Status: "open", Score: 81}
	stmt := "UPDATE orders SET status='closed', score=RAND() WHERE id=42;"
	primary := statementReplay(1)
	statementReplica := statementReplay(2)
	rowLog := struct {
		Table  string `json:"t"`
		Where  order  `json:"where"`
		Before order  `json:"before"`
		After  order  `json:"after"`
	}{"orders", before, before, primary}
	rowReplica := rowReplay(rowLog.After)
	event := logicalEvent{"orders", "u", 42, map[string]any{"status": "closed", "score": primary.Score}}
	logicalReplica := logicalReplay(before, event)

	fmt.Println("=== 1 同一条 UPDATE，三种日志长什么样 ===")
	fmt.Printf("STATEMENT  %s  (%d B)\n", stmt, len(stmt))
	b, _ := json.Marshal(rowLog)
	fmt.Printf("ROW        %s  (%d B)\n", b, len(b))
	b, _ = json.Marshal(event)
	fmt.Printf("LOGICAL    %s  (%d B)\n", b, len(b))

	fmt.Println("\n=== 2 主库执行后，备库重放结果 ===")
	fmt.Printf("主库执行          id=%d status=%s score=%d\n", primary.ID, primary.Status, primary.Score)
	fmt.Printf("STATEMENT 备库重放 id=%d status=%s score=%d\n", statementReplica.ID, statementReplica.Status, statementReplica.Score)
	fmt.Printf("ROW       备库重放 id=%d status=%s score=%d\n", rowReplica.ID, rowReplica.Status, rowReplica.Score)
	fmt.Printf("LOGICAL   备库重放 id=%d status=%s score=%d\n", logicalReplica.ID, logicalReplica.Status, logicalReplica.Score)

	fmt.Println("\n=== 3 一条语句改成 10 万行：日志体积 ===")
	const n = 100000
	fmt.Printf("STATEMENT %d 条 × %d B = %d B\n", 1, len(stmt), len(stmt))
	rowEach := jsonBytes(rowLog)
	logEach := jsonBytes(event)
	fmt.Printf("ROW       %d 条 × %d B = %d B\n", n, rowEach, n*rowEach)
	fmt.Printf("LOGICAL   %d 条 × %d B = %d B\n", n, logEach, n*logEach)

	fmt.Println("\n=== 4 定位一行要比较多少次（表内 10000 行）===")
	fmt.Println("有主键：按 id=42 定位，1 次比较")
	fmt.Println("无主键：逐行比对所有列，最多 10000 次比较")
}
