// 生产版配套客户端：验证 echo 服务器的三条路径。
// 用法：go run . <port>
//   - 路径1：发 "ping-11.4"，期望原样回显（证明 epoll_wait→read→write 通了）
//   - 路径2：发 10000 B 大包，期望完整读回（证明 ET 读到 EAGAIN 的骨架正确）
//   - 路径3：并发 50 个连接各自回声（证明一个 event loop 管多条连接）
package main

import (
    "bytes"
    "fmt"
    "io"
    "net"
    "os"
    "strconv"
    "sync"
    "time"
)

const addr = "127.0.0.1:"

func roundTrip(port, payload string) (string, error) {
    c, err := net.DialTimeout("tcp", addr+port, 2*time.Second)
    if err != nil { return "", err }
    defer c.Close()
    c.SetDeadline(time.Now().Add(3 * time.Second))
    if _, err := io.WriteString(c, payload); err != nil { return "", err }
    buf := make([]byte, 65536)
    n, err := c.Read(buf)
    if err != nil { return "", err }
    return string(buf[:n]), nil
}

func main() {
    if len(os.Args) != 2 { fmt.Fprintln(os.Stderr, "usage: client <port>"); os.Exit(2) }
    port := os.Args[1]

    got, err := roundTrip(port, "ping-11.4")
    if err != nil { fmt.Printf("路径1 小包回声: ERR %v\n", err) } else {
        fmt.Printf("路径1 小包回声: 发=ping-11.4 收=%s 一致=%t\n", got, got == "ping-11.4")
    }

    big := bytes.Repeat([]byte("x"), 10000)
    got2, err := roundTrip(port, string(big))
    if err != nil { fmt.Printf("路径2 大包回声: ERR %v\n", err) } else {
        fmt.Printf("路径2 大包回声: 发=%d B 收=%d B 完整=%t\n", len(big), len(got2), bytes.Equal(big, []byte(got2)))
    }

    const n = 50
    var wg sync.WaitGroup
    var ok, fail int
    var mu sync.Mutex
    for i := 0; i < n; i++ {
        wg.Add(1)
        go func(i int) {
            defer wg.Done()
            msg := "conn-" + strconv.Itoa(i)
            r, err := roundTrip(port, msg)
            mu.Lock()
            if err == nil && r == msg { ok++ } else { fail++ }
            mu.Unlock()
        }(i)
    }
    wg.Wait()
    fmt.Printf("路径3 并发连接: 成功=%d 失败=%d（共 %d 条，单个 epoll 实例）\n", ok, fail, n)
}
