package main

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

var upgrader = websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}

type session struct {
	c  *websocket.Conn
	mu sync.Mutex
}

func (s *session) send(text string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.c.WriteMessage(websocket.TextMessage, []byte(text))
}

func main() {
	// 固定 8 条历史消息，避免时间戳/随机计数让两端回显漂移。
	history := make([]string, 8)
	for i := range history {
		history[i] = fmt.Sprintf("seq:%d", i+1)
	}

	http.HandleFunc("/ws", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("token") != "t-811" {
			http.Error(w, "bad token", http.StatusUnauthorized)
			return
		}
		c, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			fmt.Println("UPGRADE_FAIL 代理没把 Upgrade 转上来")
			return
		}
		defer c.Close()
		fmt.Println("HANDSHAKE 101")
		s := &session{c: c}
		_ = c.WriteControl(websocket.PingMessage, []byte("probe"), time.Now().Add(time.Second))

		// reader 同时做两件事：发现半开连接，回答应用心跳。
		go func() {
			for {
				_, msg, err := c.ReadMessage()
				if err != nil {
					fmt.Println("HALF_OPEN_DETECTED")
					return
				}
				if strings.HasPrefix(string(msg), "hb:") {
					_ = s.send("ack:" + strings.TrimPrefix(string(msg), "hb:"))
				}
			}
		}()

		last, _ := strconv.Atoi(r.URL.Query().Get("last"))
		fmt.Printf("REPLAY from=%d to=%d\n", last+1, len(history))
		for i := last; i < len(history); i++ {
			if err := s.send(history[i]); err != nil {
				fmt.Println("WRITE_FAIL 半开连接被检出")
				return
			}
			time.Sleep(250 * time.Millisecond)
		}
		time.Sleep(1500 * time.Millisecond)
	})

	fmt.Println("SERVER_READY 127.0.0.1:9000")
	if err := http.ListenAndServe("127.0.0.1:9000", nil); err != nil {
		panic(err)
	}
}
