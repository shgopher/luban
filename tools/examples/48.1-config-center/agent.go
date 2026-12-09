package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand"
	"os"
	"sync"
	"time"

	rpctypes "go.etcd.io/etcd/api/v3/v3rpc/rpctypes"
	clientv3 "go.etcd.io/etcd/client/v3"
	"go.uber.org/zap"
)

func sha256hex(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

type Snapshot struct {
	Agent      string    `json:"agent"`
	Group      string    `json:"group"`
	Config     Config    `json:"config"`
	AppliedRev int64     `json:"applied_rev"`
	AppliedAt  time.Time `json:"applied_at"`
}

type Update struct {
	Version string
	Applied bool
	At      time.Time
}

type Agent struct {
	name      string
	group     string
	cli       *clientv3.Client
	snapPath  string
	tolerance time.Duration
	log       *Logger

	mu         sync.Mutex
	cur        Config
	appliedRev int64
	rejected   int
	updates    chan Update
	stop       chan struct{}
	skipResync bool // 场景里用来模拟“长连接断线很久”的实例
}

func NewAgent(log *Logger, name, group, snapshotPath string, tolerance time.Duration) (*Agent, error) {
	cli, err := clientv3.New(clientv3.Config{
		Endpoints:   []string{"127.0.0.1:12379"},
		DialTimeout: 800 * time.Millisecond,
		Logger:      zap.NewNop(),
	})
	if err != nil {
		return nil, err
	}
	return &Agent{
		name: name, group: group, cli: cli, snapPath: snapshotPath,
		tolerance: tolerance, log: log,
		updates: make(chan Update, 32), stop: make(chan struct{}),
	}, nil
}

func (a *Agent) client() *clientv3.Client {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.cli
}

// ResetConn 模拟中间设备重置长连接（RST）或凭证轮换：换掉底层 client，
// 让正在跑的 watch 流立刻报错，从而触发外层「退避 + 抖动」重连。
func (a *Agent) ResetConn() error {
	cli, err := clientv3.New(clientv3.Config{
		Endpoints:   []string{"127.0.0.1:12379"},
		DialTimeout: 800 * time.Millisecond,
		Logger:      zap.NewNop(),
	})
	if err != nil {
		return err
	}
	a.mu.Lock()
	old := a.cli
	a.cli = cli
	a.mu.Unlock()
	_ = old.Close()
	return nil
}

func (a *Agent) currentKey() string {
	return fmt.Sprintf("/cfg/order-service/prod/%s/current", a.group)
}
func (a *Agent) versionKey(v string) string {
	return fmt.Sprintf("/cfg/order-service/prod/%s/versions/%s", a.group, v)
}

// Start 先读本地快照（保证配置中心挂了也能启动），再尝试对齐 etcd。
func (a *Agent) Start(ctx context.Context) error {
	snap, ok := a.readSnapshot()
	if ok {
		a.mu.Lock()
		a.cur, a.appliedRev = snap.Config, snap.AppliedRev
		a.mu.Unlock()
		a.logf("启动：读到本地快照 v%s（应用时间 %s）", snap.Config.Version, snap.AppliedAt.Format("15:04:05"))
	}

	var err error
	if !a.skipResync {
		dialCtx, cancel := context.WithTimeout(ctx, 1500*time.Millisecond)
		err = a.resync(dialCtx)
		cancel()
	}
	if err != nil {
		if !ok {
			a.logf("启动失败：配置中心不可用且没有本地快照：%v", err)
			return fmt.Errorf("no snapshot and etcd unreachable: %w", err)
		}
		age := time.Since(snap.AppliedAt)
		alert := ""
		if age > a.tolerance {
			alert = fmt.Sprintf("；高优告警 config_stale=1（%s > 容忍窗口 %s）", age.Round(time.Second), a.tolerance)
		}
		a.logf("降级启动：配置中心不可用（%v），用快照 v%s 继续服务，已陈旧 %s%s", err, snap.Config.Version, age.Round(time.Second), alert)
	} else if a.skipResync {
		a.logf("断线恢复：跳过启动 LIST，从快照 revision %d 直接续 watch", a.rev())
	} else if ok {
		a.logf("启动：etcd 可用，已与快照对齐，当前 v%s", a.config().Version)
	} else {
		a.logf("启动：无快照，从 etcd 拉到 v%s", a.config().Version)
	}

	go a.watchLoop(ctx)
	return nil
}

func (a *Agent) readSnapshot() (Snapshot, bool) {
	raw, err := os.ReadFile(a.snapPath)
	if err != nil {
		return Snapshot{}, false
	}
	var s Snapshot
	if json.Unmarshal(raw, &s) != nil {
		return Snapshot{}, false
	}
	return s, true
}

func (a *Agent) writeSnapshot() {
	a.mu.Lock()
	s := Snapshot{Agent: a.name, Group: a.group, Config: a.cur, AppliedRev: a.appliedRev, AppliedAt: time.Now()}
	a.mu.Unlock()
	raw, _ := json.MarshalIndent(s, "", "  ")
	tmp := a.snapPath + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o644); err == nil {
		_ = os.Rename(tmp, a.snapPath) // 原子替换，崩溃时不会读到半个文件
	}
}

func (a *Agent) config() Config {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.cur
}

func (a *Agent) rev() int64 {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.appliedRev
}

func (a *Agent) setRev(r int64) {
	a.mu.Lock()
	if r > a.appliedRev {
		a.appliedRev = r
	}
	a.mu.Unlock()
}

// resync 做一次 LIST：拉 current 指针，再取对应版本内容并应用。
func (a *Agent) resync(ctx context.Context) error {
	rr, err := a.client().Get(ctx, a.currentKey())
	if err != nil {
		return err
	}
	if len(rr.Kvs) == 0 {
		return fmt.Errorf("current 指针不存在")
	}
	a.handle(ctx, string(rr.Kvs[0].Value), rr.Header.Revision)
	a.setRev(rr.Header.Revision)
	return nil
}

func (a *Agent) handle(ctx context.Context, ver string, rev int64) {
	if ver == "" {
		return
	}
	kr, err := a.client().Get(ctx, a.versionKey(ver))
	if err != nil || len(kr.Kvs) == 0 {
		a.logf("取版本 %s 失败：%v", ver, err)
		return
	}
	var c Config
	if err := json.Unmarshal(kr.Kvs[0].Value, &c); err != nil {
		a.logf("版本 %s 不是合法 JSON：%v", ver, err)
		return
	}

	a.mu.Lock()
	old := a.cur
	if c.Version == old.Version {
		a.mu.Unlock()
		a.logf("当前已是 v%s，无需重复应用", c.Version)
		a.updates <- Update{Version: c.Version, Applied: false, At: time.Now()}
		return
	}
	if err := validate(c); err != nil {
		a.rejected++
		a.mu.Unlock()
		a.logf("拒绝应用 v%s：%v；继续用 v%s，上报 config_rejected_total=%d", c.Version, err, old.Version, a.rejected)
		return
	}
	a.cur, a.appliedRev = c, rev
	a.mu.Unlock()
	a.logf("应用 v%s：timeout=%dms retry=%d feature=%v", c.Version, c.TimeoutMS, c.Retry, c.Feature)
	a.writeSnapshot() // 先打日志再落盘：读者看到的时间顺序才是「先生效、后持久化」
	a.updates <- Update{Version: c.Version, Applied: true, At: time.Now()}
}

func (a *Agent) watchLoop(ctx context.Context) {
	backoff := 80 * time.Millisecond
	for {
		select {
		case <-a.stop:
			return
		default:
		}
		err := a.watchOnce(ctx)
		select {
		case <-a.stop:
			return
		case <-ctx.Done():
			return
		default:
		}
		if err == nil {
			return
		}
		if errors.Is(err, rpctypes.ErrCompacted) {
			a.logf("watch 起点已被压缩（ErrCompacted），改走 LIST：重新拉全量后从新 revision 续 watch")
			if e := a.resync(ctx); e != nil {
				a.logf("LIST 失败：%v", e)
			}
		} else {
			jitter := time.Duration(rand.Int63n(int64(backoff/2+1))) - backoff/4
			wait := backoff + jitter
			if wait < 20*time.Millisecond {
				wait = 20 * time.Millisecond
			}
			a.logf("watch 中断：%v；%.0fms 后重连（退避 %.0fms + 抖动 %.0fms）", err, float64(wait.Milliseconds()), float64(backoff.Milliseconds()), float64(jitter.Milliseconds()))
			select {
			case <-time.After(wait):
			case <-a.stop:
				return
			case <-ctx.Done():
				return
			}
			backoff *= 2
			if backoff > 2*time.Second {
				backoff = 2 * time.Second
			}
			continue
		}
		backoff = 80 * time.Millisecond
	}
}

func (a *Agent) watchOnce(ctx context.Context) error {
	startRev := a.rev() + 1
	wch := a.client().Watch(ctx, a.currentKey(), clientv3.WithRev(startRev))
	for wresp := range wch {
		if wresp.Canceled {
			if wresp.Err() != nil {
				return wresp.Err()
			}
			return fmt.Errorf("watch 通道被取消")
		}
		for _, ev := range wresp.Events {
			a.handle(ctx, string(ev.Kv.Value), wresp.Header.Revision)
		}
		a.setRev(wresp.Header.Revision)
	}
	return fmt.Errorf("watch 通道关闭")
}

func (a *Agent) waitCurrent(ver string, d time.Duration) bool {
	deadline := time.Now().Add(d)
	for time.Now().Before(deadline) {
		if a.config().Version == ver {
			return true
		}
		time.Sleep(5 * time.Millisecond)
	}
	return a.config().Version == ver
}

func (a *Agent) logf(format string, args ...any) {
	a.log.Logf("["+a.name+"] "+format, args...)
}

func (a *Agent) String() string { return fmt.Sprintf("%s(%s)", a.name, a.group) }

func (a *Agent) Stop() {
	select {
	case <-a.stop:
		return
	default:
		close(a.stop)
	}
	_ = a.client().Close()
}
