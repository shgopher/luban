// 最小 webhook 接收器：把 Alertmanager 推来的每条通知按一行打印，
// 形如：RECV receiver=oncall-webhook status=firing alert=CheckoutHighErrorRate severity=P1 team=checkout
package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"path"
)

type payload struct {
	Receiver string `json:"receiver"`
	Status   string `json:"status"`
	Alerts   []struct {
		Status string            `json:"status"`
		Labels map[string]string `json:"labels"`
	} `json:"alerts"`
}

func main() {
	http.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		var p payload
		if err := json.NewDecoder(r.Body).Decode(&p); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		for _, a := range p.Alerts {
			fmt.Printf("RECV receiver=%s status=%s alert=%s severity=%s team=%s\n",
				p.Receiver, a.Status, a.Labels["alertname"], a.Labels["severity"], a.Labels["team"])
		}
		fmt.Fprintf(w, "ok path=%s\n", path.Clean(r.URL.Path))
	})
	http.ListenAndServe(":9099", nil)
}