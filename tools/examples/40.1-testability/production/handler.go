package payment

import (
	"encoding/json"
	"errors"
	"net/http"
)

// Handler 把 HTTP 请求翻译成一次 Pay 调用；规则全在 Service 里。
func Handler(svc *Service) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/pay", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "只接受 POST", http.StatusMethodNotAllowed)
			return
		}
		var in struct {
			OrderID string  `json:"order_id"`
			Amount  int64   `json:"amount"`
			Rate    float64 `json:"rate"`
		}
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			http.Error(w, "请求体不是合法 JSON", http.StatusBadRequest)
			return
		}

		got, err := svc.Pay(in.OrderID, in.Amount, in.Rate)
		if err != nil {
			if errors.Is(err, ErrInvalidAmount) {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(got); err != nil {
			return
		}
	})
	return mux
}
