package main

// 轻量 MQTT 接入压测器：只做 CONNECT/CONNACK 和 PINGREQ/PINGRESP，
// 不订阅、不发消息。压的是"海量连接"本身——每台设备一条长连接，
// 这与真实设备端的行为一致（连上以后绝大多数时间只是在等心跳）。
//
// 为什么不用 paho：paho 每建一个客户端都会起若干 goroutine 和定时器，
// 十万个客户端先把压测机自己压死，测出来的就不是 broker 的账。
// 这里一条连接只占一个 goroutine + 一个 8 字节读缓冲。

import (
	"flag"
	"fmt"
	"net"
	"sync"
	"sync/atomic"
	"time"
)

type limiter struct {
	mu       sync.Mutex
	next     time.Time
	interval time.Duration
}

// newLimiter 是令牌桶的简化版：按固定间隔发放"可以开始拨号"的许可。
// perSecond <= 0 表示不限速，谁到谁拨。
func newLimiter(perSecond int) *limiter {
	l := &limiter{}
	if perSecond > 0 {
		l.interval = time.Second / time.Duration(perSecond)
	}
	return l
}

func (l *limiter) wait() {
	if l.interval <= 0 {
		return
	}
	l.mu.Lock()
	now := time.Now()
	if l.next.Before(now) {
		l.next = now
	}
	at := l.next
	l.next = l.next.Add(l.interval)
	l.mu.Unlock()
	if d := time.Until(at); d > 0 {
		time.Sleep(d)
	}
}

// connSet 记住当前活着的连接，退出时统一关掉。
// 不关的话 broker 要等心跳超时才发现设备掉了，下一轮压测就会看到
// 一批"幽灵连接"占着额度。
type connSet struct {
	mu sync.Mutex
	m  map[int]net.Conn
}

func newConnSet() *connSet { return &connSet{m: make(map[int]net.Conn)} }

func (c *connSet) add(id int, cn net.Conn) {
	c.mu.Lock()
	c.m[id] = cn
	c.mu.Unlock()
}

func (c *connSet) del(id int) {
	c.mu.Lock()
	delete(c.m, id)
	c.mu.Unlock()
}

func (c *connSet) closeAll() {
	c.mu.Lock()
	for _, cn := range c.m {
		cn.Close()
	}
	c.mu.Unlock()
}

var (
	connected atomic.Int64 // 当前在线连接数
	okTotal   atomic.Int64 // 累计握手成功次数
	failTotal atomic.Int64 // 累计拨号/握手失败次数
	refused   atomic.Int64 // 其中被内核直接拒绝（connection refused）
	dialErr   atomic.Int64 // 连 TCP 都没连上（超时 / 拒绝 / 路由不可达）
	writeErr  atomic.Int64 // TCP 连上了，但 CONNECT 写不出去
	readErr   atomic.Int64 // CONNECT 发出去了，但没等到 CONNACK
	rejectErr atomic.Int64 // 收到了 CONNACK，但返回码不是 0（broker 主动拒绝）
	lastRC    atomic.Int64 // 最后一次被拒的返回码，便于查是什么原因
	reconTot  atomic.Int64 // 累计重连次数
)

func connectPacket(clientID string, keepalive uint16, clean bool) []byte {
	b := []byte{0x10, 0} // 固定头：类型 CONNECT，剩余长度先占位
	body := len(b)
	b = append(b, 0x00, 0x04, 'M', 'Q', 'T', 'T', 0x04) // 协议名 MQTT、级别 4（3.1.1）
	var flags byte
	if clean {
		flags |= 0x02 // clean session
	}
	b = append(b, flags, byte(keepalive>>8), byte(keepalive))
	b = append(b, byte(len(clientID)>>8), byte(len(clientID)))
	b = append(b, clientID...)
	b[1] = byte(len(b) - body) // 客户端 ID 很短，剩余长度必定只占 1 字节
	return b
}

func device(id int, broker string, keepalive time.Duration, clean bool, srcIPs int,
	ramp, reconn *limiter, stop <-chan struct{}, reg *connSet, wg *sync.WaitGroup) {
	defer wg.Done()
	buf := make([]byte, 8)
	first := true

	for {
		select {
		case <-stop:
			return
		default:
		}
		if first {
			ramp.wait() // 首次建连按 -rate 排队
			first = false
		} else {
			reconn.wait() // 重连按 -rrate 排队；不限速时就是立刻重拨
		}

		// 每条连接固定一个源 IP（设备在现实中本来就来自不同 IP）。
		// 一个 (源 IP, 源端口) 组合只能占一次，端口范围就那么大。
		dialer := net.Dialer{Timeout: 5 * time.Second}
		if srcIPs > 1 {
			dialer.LocalAddr = &net.TCPAddr{IP: net.IPv4(127, 0, 0, byte(2+id%srcIPs))}
		}
		conn, err := dialer.Dial("tcp", broker)
		if err != nil {
			dialErr.Add(1)
			failTotal.Add(1)
			if opErr, ok := err.(*net.OpError); ok && opErr.Err != nil &&
				opErr.Err.Error() == "connect: connection refused" {
				refused.Add(1)
			}
			reconTot.Add(1)
			continue
		}

		conn.SetDeadline(time.Now().Add(5 * time.Second))
		if _, err := conn.Write(connectPacket(fmt.Sprintf("dev-%d", id), uint16(keepalive.Seconds()), clean)); err != nil {
			conn.Close()
			writeErr.Add(1)
			failTotal.Add(1)
			reconTot.Add(1)
			continue
		}
		// CONNACK = 20 02 <标志> <返回码>，返回码 0 才算连上
		n, err := conn.Read(buf)
		if err != nil || n < 4 || buf[0] != 0x20 {
			conn.Close()
			readErr.Add(1)
			failTotal.Add(1)
			reconTot.Add(1)
			continue
		}
		if buf[3] != 0 { // broker 回了一个非 0 返回码：拒绝连接
			conn.Close()
			rejectErr.Add(1)
			lastRC.Store(int64(buf[3]))
			failTotal.Add(1)
			reconTot.Add(1)
			continue
		}

		okTotal.Add(1)
		connected.Add(1)
		reg.add(id, conn)

		// 连上以后只等：读超时（keepalive/2）就发一次 PINGREQ
		conn.SetDeadline(time.Now().Add(keepalive / 2))
		for {
			_, rerr := conn.Read(buf)
			if rerr == nil {
				continue // 收到 PINGRESP
			}
			if ne, ok := rerr.(net.Error); ok && ne.Timeout() {
				conn.SetDeadline(time.Now().Add(keepalive / 2))
				if _, werr := conn.Write([]byte{0xC0, 0x00}); werr != nil { // PINGREQ
					break
				}
				continue
			}
			break // 真断了：broker 重启、被踢、网络断
		}

		reg.del(id)
		conn.Close()
		connected.Add(-1)
		select {
		case <-stop: // 是压测器自己收工关的，不算一次断线重连
			return
		default:
		}
		reconTot.Add(1)
	}
}

func main() {
	broker := flag.String("broker", "127.0.0.1:1883", "broker 地址")
	n := flag.Int("n", 10000, "同时保持的连接数")
	rate := flag.Int("rate", 0, "建连速率上限（条/秒），0 = 不限")
	rrate := flag.Int("rrate", 0, "断线重连速率上限（条/秒），0 = 不限（立刻重连）")
	hold := flag.Duration("hold", 20*time.Second, "保持时长，到点断开退出")
	keepalive := flag.Duration("keepalive", 60*time.Second, "心跳间隔")
	clean := flag.Bool("clean", true, "clean session")
	srcIPs := flag.Int("srcip", 1, "用几个源 IP（127.0.0.2、127.0.0.3…）；单机压测时源端口先被打光，要靠多 IP 才有更多端口可用")
	flag.Parse()

	fmt.Printf("目标 %s：%d 条连接，建连限速 %d/s，重连限速 %d/s，保持 %v，clean=%v，源 IP %d 个\n",
		*broker, *n, *rate, *rrate, *hold, *clean, *srcIPs)

	ramp, reconn := newLimiter(*rate), newLimiter(*rrate)
	reg := newConnSet()
	stop := make(chan struct{})
	var wg sync.WaitGroup

	start := time.Now()
	var lastOK, lastFail int64

	done := make(chan struct{})
	go func() {
		tk := time.NewTicker(time.Second)
		defer tk.Stop()
		for {
			select {
			case <-done:
				return
			case <-tk.C:
				ok, fail := okTotal.Load(), failTotal.Load()
				fmt.Printf("[%5.1fs] 在线 %6d  成功 %5d/s  失败 %5d/s | 累计失败 %6d = 拨号 %6d(refused %6d) + 写 %6d + 等 CONNACK %6d + 被拒 %6d(rc=%d) | 重连 %6d\n",
					time.Since(start).Seconds(), connected.Load(),
					ok-lastOK, fail-lastFail, fail,
					dialErr.Load(), refused.Load(), writeErr.Load(), readErr.Load(),
					rejectErr.Load(), lastRC.Load(), reconTot.Load())
				lastOK, lastFail = ok, fail
			}
		}
	}()

	wg.Add(*n)
	for i := 0; i < *n; i++ {
		go device(i, *broker, *keepalive, *clean, *srcIPs, ramp, reconn, stop, reg, &wg)
	}

	time.Sleep(*hold)
	close(stop)
	close(done)
	reg.closeAll()

	waitDone := make(chan struct{})
	go func() { wg.Wait(); close(waitDone) }()
	select {
	case <-waitDone:
	case <-time.After(10 * time.Second):
	}

	fmt.Printf("\n总结：目标 %d 条，握手成功累计 %d 次，失败累计 %d 次（拨号 %d / refused %d / 写 %d / 等 CONNACK %d / 被拒 %d，最后返回码 %d），重连累计 %d 次\n",
		*n, okTotal.Load(), failTotal.Load(), dialErr.Load(), refused.Load(),
		writeErr.Load(), readErr.Load(), rejectErr.Load(), lastRC.Load(), reconTot.Load())
	fmt.Printf("总耗时 %v，退出时仍有 %d 条在线\n",
		time.Since(start).Round(time.Millisecond), connected.Load())
}
