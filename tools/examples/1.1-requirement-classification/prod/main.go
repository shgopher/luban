package main

import (
	"fmt"
	"log"
	"net/http"
	"os"
	"strconv"
	"sync"
	"time"
)

var (
	mu         sync.Mutex
	inFlight   int
	slowAbove  int
	baseMS     int
	slowMS     int
)

func handler(w http.ResponseWriter, r *http.Request) {
	mu.Lock()
	inFlight++
	cur := inFlight
	mu.Unlock()
	defer func() {
		mu.Lock()
		inFlight--
		mu.Unlock()
	}()

	d := time.Duration(baseMS) * time.Millisecond
	if cur > slowAbove {
		d += time.Duration(slowMS) * time.Millisecond
	}
	time.Sleep(d)
	w.Header().Set("Content-Type", "application/json")
	fmt.Fprintf(w, `{"ok":true,"inflight":%d,"sleep_ms":%d}`, cur, int(d/time.Millisecond))
}

func envInt(key string, def int) int {
	v := os.Getenv(key)
	if v == "" {
		return def
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		log.Fatalf("bad %s=%q: %v", key, v, err)
	}
	return n
}

func main() {
	baseMS = envInt("BASE_MS", 5)
	slowMS = envInt("SLOW_MS", 300)
	slowAbove = envInt("SLOW_ABOVE", 20)
	addr := os.Getenv("ADDR")
	if addr == "" {
		addr = ":18081"
	}
	log.Printf("server_ready addr=%s base_ms=%d slow_above=%d slow_ms=%d", addr, baseMS, slowAbove, slowMS)
	log.Fatal(http.ListenAndServe(addr, http.HandlerFunc(handler)))
}
