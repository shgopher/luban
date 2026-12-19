// 原理版：40 行内存模拟「本机连接 -> 本地缓存 -> 共享路由表」三级查找与主动失效，不依赖 Redis/WebSocket。
package main

import "fmt"

type gateway struct {
	id    string
	conns map[string]bool   // 这台网关上当前有哪些用户连接
	cache map[string]string // uid -> gwId，本地路由缓存
}

var routes = map[string]string{"u1": "gw1", "u2": "gw2", "u3": "gw1"} // 共享路由表（生产里是 Redis）
var redisLookups int                                                  // 查了几次共享路由表

func (g *gateway) lookup(uid string) string {
	if g.conns[uid] { // 1 本机就有连接：0 次路由查询
		return g.id
	}
	if gw, ok := g.cache[uid]; ok { // 2 本地缓存命中：0 次共享路由表
		return gw
	}
	redisLookups++ // 3 只有未命中才查一次共享路由表，并写回缓存
	gw := routes[uid]
	g.cache[uid] = gw
	return gw
}

func (g *gateway) invalidate(uid string) { delete(g.cache, uid) } // 收到失效通知：只清这个 uid

func main() {
	// gw1 上连着 u1、u3；gw2 上连着 u2。现在所有下行都从 gw2 进来。
	gw2 := &gateway{"gw2", map[string]bool{"u2": true}, map[string]string{}}
	send := []string{"u1", "u2", "u3", "u1", "u1", "u3", "u2", "u1", "u3", "u2"}
	for i, uid := range send {
		fmt.Printf("msg%d uid=%s -> %s lookups=%d\n", i+1, uid, gw2.lookup(uid), redisLookups)
	}
	routes["u1"] = "gw2" // u1 从 gw1 切到 gw2：注册新连接后广播失效通知
	gw2.invalidate("u1")
	fmt.Printf("after u1 moves: next -> %s lookups=%d\n", gw2.lookup("u1"), redisLookups)
}
