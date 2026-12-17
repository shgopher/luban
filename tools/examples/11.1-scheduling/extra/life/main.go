package main

import (
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"syscall"
	"time"
)

func main() {
	switch os.Getenv("MODE") {
	case "child":
		return
	case "zombie":
		cmd := exec.Command(os.Args[0], "noop")
		cmd.Env = append(os.Environ(), "MODE=child")
		if err := cmd.Start(); err != nil {
			panic(err)
		}
		fmt.Printf("child_pid=%d\n", cmd.Process.Pid)
		time.Sleep(3 * time.Second) // 故意不 Wait，子进程停在 Z
		cmd.Wait()
		fmt.Println("reaped=yes")
		time.Sleep(1 * time.Second)
	case "term":
		ch := make(chan os.Signal, 1)
		signal.Notify(ch, syscall.SIGTERM)
		fmt.Println("ready")
		<-ch
		fmt.Println("caught=SIGTERM")
	case "ignore":
		signal.Ignore(syscall.SIGTERM)
		fmt.Println("ready")
		time.Sleep(10 * time.Second)
	default:
		fmt.Println("noop")
	}
}
