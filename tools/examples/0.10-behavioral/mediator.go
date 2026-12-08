package main

import "sync"

// chatHub：参与者只认识 hub，彼此不知道对方存在。
type chatHub struct {
	mu    sync.Mutex
	users map[string]chan string
}

func newChatHub() *chatHub { return &chatHub{users: map[string]chan string{}} }

func (h *chatHub) Join(name string) <-chan string {
	h.mu.Lock()
	defer h.mu.Unlock()
	ch := make(chan string, 8)
	h.users[name] = ch
	return ch
}

func (h *chatHub) Leave(name string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if ch, ok := h.users[name]; ok {
		delete(h.users, name)
		close(ch)
	}
}

// Send 只做路由：给除发送者外的每个在线用户投递一次，返回投递数。
func (h *chatHub) Send(from, msg string) int {
	h.mu.Lock()
	defer h.mu.Unlock()
	n := 0
	for name, ch := range h.users {
		if name == from {
			continue
		}
		select {
		case ch <- msg:
			n++
		default: // 慢订阅者：丢弃，不拖住发送方
		}
	}
	return n
}

func (h *chatHub) Count() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.users)
}
