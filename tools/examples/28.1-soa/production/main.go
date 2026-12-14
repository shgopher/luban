// 生产版：两个真实进程，用 HTTP + JSON 演示粗粒度业务动作与契约版本治理。
package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"strings"
	"time"
)

type mergeRequest struct {
	Schema   string `json:"schema"`
	SourceID string `json:"source_id"`
	TargetID string `json:"target_id"`
	Operator string `json:"operator"`
	Reason   string `json:"reason"` // v2 新增的必填字段
}

type mergeReply struct {
	OK             bool   `json:"ok"`
	Schema         string `json:"schema"`
	Message        string `json:"message"`
	AffectedOrders int    `json:"affected_orders,omitempty"`
	Owner          string `json:"owner"`
}

const steps = 7

func main() {
	mode := flag.String("mode", "server", "server | client")
	addr := flag.String("addr", "127.0.0.1:38081", "监听 / 连接地址")
	service := flag.String("schema", "v1", "服务端当前契约版本：v1 | v2")
	step := flag.Int("step-ms", 1, "每个内部步骤耗时（毫秒）")
	call := flag.String("call", "coarse", "coarse | fine | badfield | v2")
	reqSchema := flag.String("req-schema", "v1", "客户端声明的契约版本")
	timeout := flag.Int("timeout-ms", 2000, "客户端超时（毫秒）")
	flag.Parse()

	if *mode == "server" {
		mux := http.NewServeMux()
		mux.HandleFunc("/mergeCustomer", func(w http.ResponseWriter, r *http.Request) {
			dec := json.NewDecoder(r.Body)
			dec.DisallowUnknownFields()
			var req mergeRequest
			if err := dec.Decode(&req); err != nil {
				http.Error(w, "400 契约不符: "+err.Error(), http.StatusBadRequest)
				return
			}
			if req.SourceID == "" || req.TargetID == "" {
				http.Error(w, "400 契约不符: 缺少 source_id 或 target_id", http.StatusBadRequest)
				return
			}
			if req.Schema != "v1" && req.Schema != "v2" {
				http.Error(w, "400 契约不符: 未知 schema="+req.Schema, http.StatusBadRequest)
				return
			}
			if *service == "v1" && req.Schema != "v1" {
				http.Error(w, "400 契约不符: 服务只提供 v1，收到 "+req.Schema, http.StatusBadRequest)
				return
			}
			if req.Schema == "v2" && req.Reason == "" {
				http.Error(w, "400 契约不符: v2 必填 reason 缺失", http.StatusBadRequest)
				return
			}
			for i := 0; i < steps; i++ {
				time.Sleep(time.Duration(*step) * time.Millisecond)
			}
			out := mergeReply{OK: true, Schema: req.Schema, Message: "merged", Owner: "customer-team"}
			if req.Schema == "v2" {
				out.AffectedOrders = 3
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(out)
			log.Printf("mergeCustomer schema=%s source=%s target=%s steps=%d", req.Schema, req.SourceID, req.TargetID, steps)
		})
		mux.HandleFunc("/step", func(w http.ResponseWriter, r *http.Request) {
			time.Sleep(time.Duration(*step) * time.Millisecond)
			fmt.Fprintf(w, "{\"step\":%s,\"ok\":true}\n", r.URL.Query().Get("n"))
		})
		log.Printf("服务已启动：addr=%s schema=%s step=%dms", *addr, *service, *step)
		log.Fatal(http.ListenAndServe(*addr, mux))
	}

	client := &http.Client{Timeout: time.Duration(*timeout) * time.Millisecond}
	if *call == "fine" {
		total := time.Now()
		for i := 1; i <= steps; i++ {
			begin := time.Now()
			resp, err := client.Get("http://" + *addr + fmt.Sprintf("/step?n=%d", i))
			if err != nil {
				fmt.Printf("第 %d 次调用失败：%v\n", i, err)
				os.Exit(1)
			}
			body, _ := io.ReadAll(resp.Body)
			_ = resp.Body.Close()
			fmt.Printf("第 %d 次：status=%d body=%s用时 %v\n", i, resp.StatusCode, strings.TrimSpace(string(body)), time.Since(begin))
		}
		fmt.Printf("细粒度合计：%d 次往返，用时 %v\n", steps, time.Since(total))
		return
	}

	body := fmt.Sprintf(`{"schema":%q,"source_id":"C-1001","target_id":"C-2002","operator":"u-7"`, *reqSchema)
	switch *call {
	case "badfield":
		body += `,"extra":"not-in-contract"`
	case "v2":
		body = `{"schema":"v2","source_id":"C-1001","target_id":"C-2002","operator":"u-7","reason":"duplicate"`
	}
	body += "}"

	begin := time.Now()
	resp, err := client.Post("http://"+*addr+"/mergeCustomer", "application/json", bytes.NewBufferString(body))
	if err != nil {
		fmt.Printf("调用失败：%v（用时 %v）\n", err, time.Since(begin))
		os.Exit(1)
	}
	out, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	fmt.Printf("请求：%s\n", body)
	fmt.Printf("响应：status=%d body=%s用时 %v\n", resp.StatusCode, strings.TrimSpace(string(out)), time.Since(begin))
	if resp.StatusCode != http.StatusOK {
		os.Exit(1)
	}
}
