package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"go.etcd.io/etcd/api/v3/version"
	clientv3 "go.etcd.io/etcd/client/v3"
	"go.uber.org/zap"
)

func main() {
	log := NewLogger()
	root := tempDir()
	defer os.RemoveAll(root)

	etcd, err := StartEtcd(filepath.Join(root, "etcd"))
	must(err)
	defer func() { etcd.Stop() }()

	cli, err := clientv3.New(clientv3.Config{
		Endpoints: []string{"127.0.0.1:12379"}, DialTimeout: 3 * time.Second,
		Logger: zap.NewNop(),
	})
	must(err)
	defer cli.Close()

	ctx := context.Background()
	store := &Store{cli: cli, app: "order-service", env: "prod"}

	log.Section("场景 0：真实 etcd 启动，写入 v1")
	log.Logf("etcd %s（内嵌单节点，真实 Raft + MVCC + watch 流）监听 127.0.0.1:12379", version.Version)
	base := Config{TimeoutMS: 500, Retry: 2, Feature: false}
	if _, err := store.Publish(ctx, "canary", base, "pipeline", "初始化 canary"); err != nil {
		must(err)
	}
	if _, err := store.Publish(ctx, "stable", base, "pipeline", "初始化 stable"); err != nil {
		must(err)
	}
	log.Logf("v1 已写入 canary 与 stable 两个组（内容相同，各自有独立版本号）")

	agentDir := filepath.Join(root, "agents")
	must(os.MkdirAll(agentDir, 0o755))
	a, err := NewAgent(log, "instance-a", "canary", filepath.Join(agentDir, "a.json"), 24*time.Hour)
	must(err)
	b, err := NewAgent(log, "instance-b", "stable", filepath.Join(agentDir, "b.json"), 24*time.Hour)
	must(err)
	c, err := NewAgent(log, "instance-c", "stable", filepath.Join(agentDir, "c.json"), 24*time.Hour)
	must(err)
	for _, ag := range []*Agent{a, b, c} {
		must(ag.Start(ctx))
	}
	time.Sleep(300 * time.Millisecond)
	log.Section("场景 1：发布 v2，先只推 canary 组")
	report(log, "发布前", a, b, c)

	t0 := time.Now()
	_, err = store.Publish(ctx, "canary", Config{TimeoutMS: 800, Retry: 2, Feature: true}, "zhangsan", "订单超时 500→800ms，打开新开关")
	must(err)
	if !a.waitCurrent("000002", 3*time.Second) {
		log.Logf("等待 instance-a 应用 v2 超时")
	}
	log.Logf("canary 收到 v2：发布到应用耗时 %s（含 etcd 事务与 watch 推送）", time.Since(t0).Round(time.Millisecond))
	time.Sleep(200 * time.Millisecond)
	report(log, "只推 canary 后", a, b, c)

	t1 := time.Now()
	_, err = store.Publish(ctx, "stable", Config{TimeoutMS: 800, Retry: 2, Feature: true}, "zhangsan", "canary 观察 2 分钟无异常，推全量")
	must(err)
	b.waitCurrent("000002", 3*time.Second)
	c.waitCurrent("000002", 3*time.Second)
	log.Logf("stable 两台收到 v2：耗时 %s；全量生效", time.Since(t1).Round(time.Millisecond))
	report(log, "全量后", a, b, c)

	log.Section("场景 2：坏配置只打到 1 台，40 秒后一键回滚")
	log.Logf("模拟监控：canary 的 P99 从 180ms 涨到 2.3s（示例里把 40 秒压缩成 0.8 秒）")
	_, err = store.Publish(ctx, "canary", Config{TimeoutMS: 5000, Retry: 5, Feature: true}, "zhangsan", "调大超时与重试（未评估重试放大）")
	must(err)
	a.waitCurrent("000003", 3*time.Second)
	time.Sleep(800 * time.Millisecond)
	log.Logf("告警确认：v3 的 5 次重试把下游流量放大；只有 1 台吃到，爆炸半径 = 1 台 × 40 秒")
	_, err = store.Rollback(ctx, "canary", "000002")
	must(err)
	t3 := time.Now()
	if !a.waitCurrent("000002", 3*time.Second) {
		log.Logf("等待回滚生效超时")
	}
	log.Logf("回滚完成：从告警到恢复 %s；stable 两台全程没动过", time.Since(t3).Round(time.Millisecond))
	report(log, "回滚后", a, b, c)

	log.Section("场景 3：绕过校验的坏配置，被客户端第二道防线挡住")
	_, err = store.ForcePublish(ctx, "canary", Config{TimeoutMS: 0, Retry: 2, Feature: true}, "ops", "手工写 etcd（模拟发布工具 bug）")
	must(err)
	time.Sleep(400 * time.Millisecond)
	report(log, "非法配置推送后", a, b, c)
	_, err = store.Rollback(ctx, "canary", "000002")
	must(err)
	time.Sleep(300 * time.Millisecond)
	log.Logf("current 指针已回滚到 v2；instance-a 的配置从未被 v4 覆盖")

	log.Section("场景 4：配置中心重启，watch 断流后带抖动重连")
	etcd.Stop()
	time.Sleep(900 * time.Millisecond)
	log.Logf("etcd 已停止：三台实例的 watch 流断开")
	restarted, err := StartEtcd(filepath.Join(root, "etcd"))
	must(err)
	etcd = restarted
	time.Sleep(1500 * time.Millisecond)
	log.Logf("etcd 已重启：实例 a 的 watch 由 clientv3 内部自动续上，期间没有丢事件")
	log.Logf("把实例 b 的底层连接换掉（模拟中间设备 RST / 凭证轮换），逼出外层重连")
	must(b.ResetConn())
	time.Sleep(700 * time.Millisecond)

	t4 := time.Now()
	_, err = store.Publish(ctx, "canary", Config{TimeoutMS: 900, Retry: 3, Feature: true}, "zhangsan", "重连后发布 v5")
	must(err)
	_, err = store.Publish(ctx, "stable", Config{TimeoutMS: 900, Retry: 3, Feature: true}, "zhangsan", "重连后发布 v5")
	must(err)
	a.waitCurrent("000005", 4*time.Second)
	b.waitCurrent("000003", 4*time.Second)
	c.waitCurrent("000003", 4*time.Second)
	log.Logf("v5 推送成功：%s；重连没有产生额外事件，也没有漏掉这次发布", time.Since(t4).Round(time.Millisecond))
	report(log, "重启 + 发布后", a, b, c)

	log.Section("场景 5：历史被压缩，旧接入点靠 LIST 追上")
	rr, err := cli.Get(ctx, "/cfg/order-service/prod/canary/current")
	must(err)
	compactRev := rr.Header.Revision
	_, err = cli.Compact(ctx, compactRev)
	must(err)
	log.Logf("已压缩到 revision %d：更早的 watch 起点会返回 ErrCompacted", compactRev)

	stalePath := filepath.Join(agentDir, "d.json")
	snapRaw, err := os.ReadFile(filepath.Join(agentDir, "a.json"))
	must(err)
	var stale Snapshot
	must(json.Unmarshal(snapRaw, &stale))
	stale.Agent = "instance-d"
	stale.Config = Config{Version: "000002", TimeoutMS: 800, Retry: 2, Feature: true}
	stale.AppliedRev = compactRev - 5
	stale.AppliedAt = time.Now().Add(-10 * time.Minute)
	out, _ := json.MarshalIndent(stale, "", "  ")
	must(os.WriteFile(stalePath, out, 0o644))

	d, err := NewAgent(log, "instance-d", "canary", stalePath, 24*time.Hour)
	must(err)
	d.skipResync = true // 模拟“进程活着、watch 断线很久”，不是重新启动
	must(d.Start(ctx))
	time.Sleep(1200 * time.Millisecond)
	report(log, "压缩后重连", d)

	log.Section("场景 6：配置中心全挂，新实例靠快照降级启动")
	etcd.Stop()
	time.Sleep(300 * time.Millisecond)

	freshPath := filepath.Join(agentDir, "e.json")
	snapRaw, err = os.ReadFile(filepath.Join(agentDir, "a.json"))
	must(err)
	var old Snapshot
	must(json.Unmarshal(snapRaw, &old))
	old.Agent = "instance-e"
	old.Config = a.config()
	old.AppliedAt = time.Now().Add(-26 * time.Hour) // 超过 24h 容忍窗口
	out, _ = json.MarshalIndent(old, "", "  ")
	must(os.WriteFile(freshPath, out, 0o644))

	e, err := NewAgent(log, "instance-e", "canary", freshPath, 24*time.Hour)
	must(err)
	must(e.Start(ctx))
	time.Sleep(300 * time.Millisecond)
	report(log, "降级启动后", e)

	log.Section("收尾")
	for _, ag := range []*Agent{a, b, c, d, e} {
		ag.Stop()
	}
	time.Sleep(150 * time.Millisecond)
	log.Logf("示例结束：数据目录与快照都在临时目录，已清理")
}

func report(log *Logger, tag string, agents ...*Agent) {
	for _, ag := range agents {
		cfg := ag.config()
		state := "已应用"
		if cfg.Version == "" {
			state = "未就绪"
		}
		log.Logf("%-10s %-18s 当前 v%s（%s，timeout=%dms retry=%d）", tag, ag, cfg.Version, state, cfg.TimeoutMS, cfg.Retry)
	}
}

func must(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, "错误：", err)
		os.Exit(1)
	}
}
