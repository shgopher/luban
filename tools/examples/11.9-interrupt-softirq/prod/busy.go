package main

// 只做一件事：持续占用一个 CPU，直到被 kill。用来让 /proc/stat 的 user 列真的涨。
import (
	"os"
	"os/signal"
	"syscall"
	"time"
)

func main() {
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGTERM, syscall.SIGINT)
	end := time.Now().Add(30 * time.Second)
	x := uint64(0)
	for {
		select {
		case <-stop:
			return
		default:
		}
		if time.Now().After(end) {
			return
		}
		x += 1
		if x%1000000 == 0 {
			time.Sleep(time.Microsecond) // 让调度器有机会把我们换成别的任务
		}
	}
}
