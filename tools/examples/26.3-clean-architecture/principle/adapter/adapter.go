// ③ 接口适配器：只在这里做「业务形状 ↔ 外部形状」的转换。
package adapter

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"time"

	"clean262/principle/entity"
)

// orderRow 是外圈自己的持久化形状：gorm/json tag 只允许出现在这里。
type orderRow struct {
	ID     string `json:"id"`
	Amount int64  `json:"amount"`
	Status string `json:"status"`
}

// FileOrderRepo 把订单追加到一个真实 JSON Lines 文件里，不用内存 map 冒充。
type FileOrderRepo struct{ Path string }

func (r *FileOrderRepo) Find(_ context.Context, id string) (*entity.Order, error) {
	f, err := os.Open(r.Path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("订单 %s 不存在", id)
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	latest := map[string]orderRow{}
	for sc.Scan() {
		var row orderRow
		if err := json.Unmarshal(sc.Bytes(), &row); err != nil {
			return nil, err
		}
		latest[row.ID] = row // 同一 id 取最后一条，模拟「最新状态」
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	row, ok := latest[id]
	if !ok {
		return nil, fmt.Errorf("订单 %s 不存在", id)
	}
	return &entity.Order{ID: row.ID, Amount: row.Amount, Status: row.Status}, nil // 边界处转回内圈形状
}

func (r *FileOrderRepo) Save(_ context.Context, o *entity.Order) error {
	f, err := os.OpenFile(r.Path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return err
	}
	defer f.Close()
	return json.NewEncoder(f).Encode(orderRow{ID: o.ID, Amount: o.Amount, Status: o.Status})
}

// FailingRepo 是第二个实现：保存一定失败。换它时②层业务代码一行不改。
type FailingRepo struct{ Err error }

func (r *FailingRepo) Find(context.Context, string) (*entity.Order, error) {
	return &entity.Order{ID: "A1001", Amount: 9900, Status: "CREATED"}, nil
}
func (r *FailingRepo) Save(context.Context, *entity.Order) error { return r.Err }

type FixedClock struct{ T time.Time }

func (c FixedClock) Now() time.Time { return c.T }
