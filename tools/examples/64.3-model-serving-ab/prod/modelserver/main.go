// 64.3 生产版：最小模型服务。启动时从 /models/<MODEL_NAME>.json 加载权重，
// /predict 用线性打分返回 {"model":"v1","score":...}，并把每次请求写到日志。
package main

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
)

type Model struct {
	Version string    `json:"version"`
	Weights []float64 `json:"weights"`
}

func main() {
	name := os.Getenv("MODEL_NAME")
	if name == "" {
		name = "v1"
	}
	path := "/models/" + name + ".json"
	b, err := os.ReadFile(path)
	if err != nil {
		log.Fatalf("load model %s: %v", name, err)
	}
	var model Model
	if err := json.Unmarshal(b, &model); err != nil {
		log.Fatalf("parse model %s: %v", name, err)
	}
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	http.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		fmt.Fprintln(w, "ok")
	})
	http.HandleFunc("/predict", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Features []float64 `json:"features"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "bad json: "+err.Error(), http.StatusBadRequest)
			return
		}
		if len(req.Features) != len(model.Weights) {
			http.Error(w, fmt.Sprintf("want %d features, got %d", len(model.Weights), len(req.Features)), http.StatusBadRequest)
			return
		}
		var score float64
		for i, w := range model.Weights {
			score += w * req.Features[i]
		}
		log.Printf("request user=%s model=%s score=%.4f", r.Header.Get("x-user-id"), model.Version, score)
		w.Header().Set("X-Model-Version", model.Version)
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{"model": model.Version, "score": score})
	})

	addr := ":" + port
	log.Printf("model=%s weights=%v listening on %s", model.Version, model.Weights, addr)
	log.Fatal(http.ListenAndServe(addr, nil))
}