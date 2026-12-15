package main

// unix dgram 丢包演示：内核队列深度有限，先连发 20 个数据报，再取出队列里剩下的。
// 只使用带 PID 的独立 socket 路径，不删除任何已有文件。

import (
	"flag"
	"fmt"
	"net"
	"os"
	"time"
)

var count = flag.Int("n", 20, "发送数据报条数")

func main() {
	flag.Parse()
	path := fmt.Sprintf("/tmp/luban1113-dgram-%d.sock", os.Getpid())
	addr := &net.UnixAddr{Name: path, Net: "unixgram"}
	recv, err := net.ListenUnixgram("unixgram", addr)
	must(err)
	send, err := net.DialUnix("unixgram", nil, addr)
	must(err)

	sent, blocked := 0, 0
	_ = send.SetWriteDeadline(time.Now().Add(200 * time.Millisecond))
	for i := 0; i < *count; i++ {
		_, err := send.Write([]byte{byte(i)})
		if err != nil {
			blocked++
			continue
		}
		sent++
	}
	_ = recv.SetReadDeadline(time.Now().Add(300 * time.Millisecond))
	got := 0
	buf := make([]byte, 64)
	for {
		_, _, err := recv.ReadFromUnix(buf)
		if err != nil {
			break
		}
		got++
	}
	fmt.Printf("dgram attempted=%d sent=%d blocked=%d recv=%d\n", *count, sent, blocked, got)
}

func must(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
