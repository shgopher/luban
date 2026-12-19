// 生产版客户端：调用 llama-server 的 OpenAI 兼容接口，打印状态码、内容与 timings。
// 用标准库即可编译；由 run.sh 在 golang 容器里执行（--network host 访问宿主机端口）。
package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"
)

type message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type request struct {
	Model       string    `json:"model"`
	Messages    []message `json:"messages"`
	MaxTokens   int       `json:"max_tokens"`
	Temperature float64   `json:"temperature"`
}

type response struct {
	Choices []struct {
		FinishReason string `json:"finish_reason"`
		Message      struct {
			Content string `json:"content"`
		} `json:"message"`
	} `json:"choices"`
	Usage struct {
		PromptTokens     int `json:"prompt_tokens"`
		CompletionTokens int `json:"completion_tokens"`
		PromptDetails    struct {
			CachedTokens int `json:"cached_tokens"`
		} `json:"prompt_tokens_details"`
	} `json:"usage"`
	Timings *struct {
		CacheN           int     `json:"cache_n"`
		PromptN          int     `json:"prompt_n"`
		PromptMS         float64 `json:"prompt_ms"`
		PromptPerSecond  float64 `json:"prompt_per_second"`
		PredictedN       int     `json:"predicted_n"`
		PredictedMS      float64 `json:"predicted_ms"`
		PredictedPerSec  float64 `json:"predicted_per_second"`
	} `json:"timings"`
	Error *struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
		Type    string `json:"type"`
	} `json:"error"`
}

func main() {
	url := flag.String("url", "http://127.0.0.1:8064/v1/chat/completions", "chat completions endpoint")
	mode := flag.String("mode", "short", "short | long | medium")
	maxTokens := flag.Int("max-tokens", 8, "max_tokens")
	flag.Parse()

	prompt := "用一句话解释什么是 KV Cache。"
	switch *mode {
	case "long":
		prompt = strings.Repeat("上下文测试。", 600)
	case "medium":
		prompt = strings.Repeat("上下文测试。", 70)
	}

	body, _ := json.Marshal(request{
		Model:       "qwen2.5-0.5b-instruct",
		Messages:    []message{{Role: "user", Content: prompt}},
		MaxTokens:   *maxTokens,
		Temperature: 0,
	})
	start := time.Now()
	resp, err := http.Post(*url, "application/json", bytes.NewReader(body))
	if err != nil {
		fmt.Fprintf(os.Stderr, "request failed: %v\n", err)
		os.Exit(1)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	elapsed := time.Since(start)

	var out response
	_ = json.Unmarshal(raw, &out)
	fmt.Printf("mode=%s http=%d wall=%.2fs\n", *mode, resp.StatusCode, elapsed.Seconds())
	if out.Error != nil {
		fmt.Printf("error: code=%d type=%s message=%s\n", out.Error.Code, out.Error.Type, out.Error.Message)
		return
	}
	if len(out.Choices) > 0 {
		fmt.Printf("content: %q finish=%s\n", out.Choices[0].Message.Content, out.Choices[0].FinishReason)
	}
	fmt.Printf("usage: prompt_tokens=%d completion_tokens=%d cached_tokens=%d\n",
		out.Usage.PromptTokens, out.Usage.CompletionTokens, out.Usage.PromptDetails.CachedTokens)
	if out.Timings != nil {
		t := out.Timings
		fmt.Printf("timings: cache_n=%d prompt_n=%d prompt_ms=%.1f prompt_per_second=%.3f predicted_n=%d predicted_ms=%.1f predicted_per_second=%.3f\n",
			t.CacheN, t.PromptN, t.PromptMS, t.PromptPerSecond, t.PredictedN, t.PredictedMS, t.PredictedPerSec)
	}
}