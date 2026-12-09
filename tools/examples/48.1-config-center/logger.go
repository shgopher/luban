package main

import (
	"fmt"
	"sync"
	"time"
)

// Logger 给每行加“场景开始后的毫秒数”，让读者能把输出和真实时序对上。
type Logger struct {
	mu sync.Mutex
	t0 time.Time
}

func NewLogger() *Logger { return &Logger{t0: time.Now()} }

func (l *Logger) Logf(format string, args ...any) {
	l.mu.Lock()
	defer l.mu.Unlock()
	fmt.Printf("[%6.0fms] %s\n", float64(time.Since(l.t0).Microseconds())/1000.0, fmt.Sprintf(format, args...))
}

func (l *Logger) Section(title string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	fmt.Printf("\n=== %s ===\n", title)
}
