package main

// 48.6 生产版（四）：真实 Nacos 2.4.3 单机。
//
// 两个场景：
//   -scenario=instance  临时实例 vs 持久实例：进程没了之后，谁消失、谁留下
//   -scenario=config    配置监听：长轮询下，一次变更多久到达客户端
//
// 单机没有副本，所以这里不测「跨节点读到旧实例列表」；那条要三节点 + 外置 MySQL，
// 缺的条件写在 README 里。

import (
	"flag"
	"fmt"
	"os"
	"time"

	"github.com/nacos-group/nacos-sdk-go/v2/clients"
	"github.com/nacos-group/nacos-sdk-go/v2/clients/naming_client"
	"github.com/nacos-group/nacos-sdk-go/v2/common/constant"
	"github.com/nacos-group/nacos-sdk-go/v2/vo"
)

var (
	addr     = flag.String("addr", "127.0.0.1", "Nacos 地址")
	port     = flag.Uint64("port", 8848, "Nacos HTTP 端口")
	scenario = flag.String("scenario", "instance", "instance | poll | config")
)

const (
	ephSvc = "luban486-web" // 临时实例
	durSvc = "luban486-db"  // 持久实例
	group  = "DEFAULT_GROUP"
	dataID = "luban486-route.yaml"
)

var t0 = time.Now()

func logf(format string, a ...any) {
	fmt.Printf("[%6dms] %s\n", time.Since(t0).Milliseconds(), fmt.Sprintf(format, a...))
}

func clientParam() vo.NacosClientParam {
	return vo.NacosClientParam{
		ClientConfig: &constant.ClientConfig{
			NamespaceId:         "public",
			TimeoutMs:           5000,
			NotLoadCacheAtStart: true,
			LogLevel:            "error",
		},
		ServerConfigs: []constant.ServerConfig{{IpAddr: *addr, Port: *port}},
	}
}

func naming() naming_client.INamingClient {
	c, err := clients.NewNamingClient(clientParam())
	if err != nil {
		fmt.Fprintln(os.Stderr, "创建 naming 客户端失败：", err)
		os.Exit(1)
	}
	return c
}

func main() {
	flag.Parse()
	switch *scenario {
	case "instance":
		runInstance()
	case "poll":
		runPoll()
	case "config":
		runConfig()
	default:
		fmt.Fprintln(os.Stderr, "未知场景：", *scenario)
		os.Exit(2)
	}
}

func runInstance() {
	nc := naming()
	// gRPC 长连接是异步建立的，刚创建客户端时还没连上，直接注册会报 UNHEALTHY。
	time.Sleep(2 * time.Second)

	// 临时实例：靠客户端心跳/长连接保活，进程没了就没了。
	var ok bool
	var err error
	for i := 0; i < 10; i++ {
		ok, err = nc.RegisterInstance(vo.RegisterInstanceParam{
			Ip: "10.0.1.21", Port: 8080, ServiceName: ephSvc, GroupName: group,
			Weight: 1, Enable: true, Healthy: true, Ephemeral: true,
		})
		if err == nil && ok {
			break
		}
		time.Sleep(500 * time.Millisecond)
	}
	if err != nil || !ok {
		fmt.Fprintln(os.Stderr, "注册临时实例失败：", err)
		os.Exit(1)
	}
	logf("注册临时实例 %s 10.0.1.21:8080（Ephemeral=true）", ephSvc)

	// 持久实例：写进存储，不会因为客户端掉线而消失，必须显式注销。
	ok, err = nc.RegisterInstance(vo.RegisterInstanceParam{
		Ip: "10.0.1.31", Port: 3306, ServiceName: durSvc, GroupName: group,
		Weight: 1, Enable: true, Healthy: true, Ephemeral: false,
	})
	if err != nil || !ok {
		fmt.Fprintln(os.Stderr, "注册持久实例失败：", err)
		os.Exit(1)
	}
	logf("注册持久实例 %s 10.0.1.31:3306（Ephemeral=false）", durSvc)

	svc, err := nc.GetService(vo.GetServiceParam{ServiceName: ephSvc, GroupName: group})
	if err == nil {
		logf("查询 %s：%d 个实例，第一个 = %s:%d", ephSvc, len(svc.Hosts), svc.Hosts[0].Ip, svc.Hosts[0].Port)
	}
	// 把退出时刻写下来，观察端从这一刻开始算，而不是从自己启动时算。
	_ = os.WriteFile("/tmp/nacos486-exit", []byte(fmt.Sprintf("%d", time.Now().UnixNano())), 0o644)
	logf("进程立即退出（不注销实例），接下来观察服务端多久清理")
	os.Exit(0)
}

func runPoll() {
	nc := naming()
	time.Sleep(2 * time.Second)
	st := time.Now()
	var exitAt time.Time
	if b, err := os.ReadFile("/tmp/nacos486-exit"); err == nil {
		var ns int64
		fmt.Sscanf(string(b), "%d", &ns)
		exitAt = time.Unix(0, ns)
	} else {
		exitAt = st
	}
	ephGone, durGone := time.Duration(0), time.Duration(0)
	for {
		el := time.Since(st)
		if ephGone == 0 {
			svc, err := nc.GetService(vo.GetServiceParam{ServiceName: ephSvc, GroupName: group})
			if err == nil && len(svc.Hosts) == 0 {
				ephGone = el
				logf("临时实例 %s 已从列表消失：进程退出后 %s",
					ephSvc, time.Since(exitAt).Round(100*time.Millisecond))
			}
		}
		if durGone == 0 {
			svc, err := nc.GetService(vo.GetServiceParam{ServiceName: durSvc, GroupName: group})
			if err == nil && len(svc.Hosts) == 0 {
				durGone = el
				logf("持久实例 %s 也消失了：%s（不该发生）", durSvc, el.Round(100*time.Millisecond))
			}
		}
		if ephGone > 0 {
			// 临时实例已经没了，再看持久实例是否还在（等 5s 足够）。
			time.Sleep(5 * time.Second)
			break
		}
		if el > 60*time.Second {
			logf("等了 60s：临时实例 gone=%v，持久实例 gone=%v", ephGone, durGone)
			break
		}
		time.Sleep(200 * time.Millisecond)
	}
	if durGone == 0 {
		svc, _ := nc.GetService(vo.GetServiceParam{ServiceName: durSvc, GroupName: group})
		logf("持久实例 %s 仍在列表里（%d 个实例）—— 它不会因为客户端掉线而消失", durSvc, len(svc.Hosts))
	}
	nc.DeregisterInstance(vo.DeregisterInstanceParam{
		Ip: "10.0.1.31", Port: 3306, ServiceName: durSvc, GroupName: group, Ephemeral: false,
	})
	logf("显式注销持久实例")
}

func runConfig() {
	cc, err := clients.NewConfigClient(clientParam())
	if err != nil {
		fmt.Fprintln(os.Stderr, "创建 config 客户端失败：", err)
		os.Exit(1)
	}
	if _, err := cc.PublishConfig(vo.ConfigParam{
		DataId: dataID, Group: group, Content: "route: v1\n",
	}); err != nil {
		fmt.Fprintln(os.Stderr, "发布失败：", err)
		os.Exit(1)
	}
	logf("发布配置 %s = route: v1", dataID)

	got := make(chan string, 4)
	if err := cc.ListenConfig(vo.ConfigParam{
		DataId: dataID, Group: group,
		OnChange: func(namespace, group, dataId, data string) {
			got <- data
		},
	}); err != nil {
		fmt.Fprintln(os.Stderr, "监听失败：", err)
		os.Exit(1)
	}
	logf("已注册监听（底层是长轮询，服务端 hold 住请求，变更才返回）")
	time.Sleep(1500 * time.Millisecond)

	st := time.Now()
	if _, err := cc.PublishConfig(vo.ConfigParam{
		DataId: dataID, Group: group, Content: "route: v2\n",
	}); err != nil {
		fmt.Fprintln(os.Stderr, "发布失败：", err)
		os.Exit(1)
	}
	logf("发布配置 = route: v2，开始计时")

	select {
	case data := <-got:
		logf("客户端收到变更：%q，端到端耗时 %s", data, time.Since(st).Round(time.Millisecond))
	case <-time.After(40 * time.Second):
		logf("40s 内没收到变更")
	}

	// 再改一次，验证监听是持续的（不是一次性的）。
	st = time.Now()
	cc.PublishConfig(vo.ConfigParam{DataId: dataID, Group: group, Content: "route: v3\n"})
	logf("再发布 = route: v3")
	select {
	case data := <-got:
		logf("第二次也收到：%q，耗时 %s（监听是持续的）", data, time.Since(st).Round(time.Millisecond))
	case <-time.After(40 * time.Second):
		logf("第二次没收到")
	}
}
