// ③ 接口适配器：gorm/HTTP 只出现在这个包。②层通过端口调用，不认识这里的类型。
package adapter

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"

	"clean263/production/entity"
	"gorm.io/gorm"
)

// orderRow 是③层自己的持久化形状：gorm tag 只落在这里，不进 entity。
type orderRow struct {
	ID     string `gorm:"primaryKey;size:32"`
	Amount int64  `gorm:"column:amount"`
	Status string `gorm:"size:16"`
}

func (orderRow) TableName() string { return "orders_263" }

// Migrate 把建表也留在③层：④层组装点不直接碰 GORM 的模型细节。
func Migrate(db *gorm.DB) error { return db.AutoMigrate(&orderRow{}) }

// GormOrderRepo 是唯一认识 *gorm.DB 的地方。
type GormOrderRepo struct{ DB *gorm.DB }

func (r *GormOrderRepo) Find(ctx context.Context, id string) (*entity.Order, error) {
	var row orderRow
	// 读者熟悉的 GORM 调用：db.WithContext(ctx).Where(...).First(&row)。
	res := r.DB.WithContext(ctx).Where("id = ?", id).First(&row)
	if errors.Is(res.Error, gorm.ErrRecordNotFound) {
		return nil, fmt.Errorf("订单 %s 不存在", id)
	}
	if res.Error != nil {
		return nil, res.Error
	}
	return &entity.Order{ID: row.ID, Amount: row.Amount, Status: row.Status}, nil // 边界处转回内圈形状
}

func (r *GormOrderRepo) Save(ctx context.Context, o *entity.Order) error {
	return r.DB.WithContext(ctx).Save(&orderRow{ID: o.ID, Amount: o.Amount, Status: o.Status}).Error
}

// HttpNotifier 通过真实 HTTP POST 调网关；网关地址/超时都是组装点给的配置。
type HttpNotifier struct {
	Endpoint string
	Client   *http.Client
}

func (n *HttpNotifier) Paid(ctx context.Context, orderID string) error {
	body, _ := json.Marshal(map[string]string{"order_id": orderID, "event": "paid"})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, n.Endpoint+"/paid", bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := n.Client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("通知网关返回 %d: %s", resp.StatusCode, string(bytes.TrimSpace(b)))
	}
	return nil
}

type FixedClock struct{ T time.Time }

func (c FixedClock) Now() time.Time { return c.T }
