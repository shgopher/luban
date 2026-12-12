package payment

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"time"
)

var ErrInvalidAmount = errors.New("金额必须大于 0")

type Clock interface{ Now() time.Time }

type Gateway interface {
	Charge(orderID string, amount int64) (txnID string, err error)
}

type PaidOrder struct {
	OrderID string    `json:"order_id"`
	TxnID   string    `json:"txn_id"`
	Amount  int64     `json:"amount"`
	PaidAt  time.Time `json:"paid_at"`
}

type Service struct {
	clock   Clock
	gateway Gateway
}

func NewService(clock Clock, gateway Gateway) *Service {
	return &Service{clock: clock, gateway: gateway}
}

// fee 是规则：给定金额与费率算出手续费，输入与输出都是值。
func fee(amount int64, rate float64) int64 {
	return int64(math.Round(float64(amount) * rate))
}

func (s *Service) Pay(orderID string, amount int64, rate float64) (PaidOrder, error) {
	if amount <= 0 {
		return PaidOrder{}, ErrInvalidAmount
	}
	total := amount + fee(amount, rate)
	txnID, err := s.gateway.Charge(orderID, total)
	if err != nil {
		return PaidOrder{}, err
	}
	return PaidOrder{OrderID: orderID, TxnID: txnID, Amount: total, PaidAt: s.clock.Now()}, nil
}

// HTTPGateway 是端口的生产实现：真的发一次 HTTP POST。
type HTTPGateway struct {
	endpoint string
	client   *http.Client
}

func NewHTTPGateway(endpoint string, timeout time.Duration) *HTTPGateway {
	return &HTTPGateway{endpoint: endpoint, client: &http.Client{Timeout: timeout}}
}

func (g *HTTPGateway) Charge(orderID string, amount int64) (string, error) {
	body, err := json.Marshal(map[string]any{"order_id": orderID, "amount": amount})
	if err != nil {
		return "", err
	}
	req, err := http.NewRequest(http.MethodPost, g.endpoint, bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := g.client.Do(req)
	if err != nil {
		return "", fmt.Errorf("网关请求失败: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("网关返回 %d", resp.StatusCode)
	}

	var out struct {
		TxnID string `json:"txn_id"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return "", fmt.Errorf("网关响应无法解析: %w", err)
	}
	return out.TxnID, nil
}
