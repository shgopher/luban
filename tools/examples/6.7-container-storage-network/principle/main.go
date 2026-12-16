// 6.7 原理版：用纯 Go 标准库演示容器存储与网络的两条核心规则。
// 规则一：数据写进「可写层」随容器消失，写进「卷」按卷的生命周期存活。
// 规则二：调用方记名字（svc-web），不记 IP；Pod 换 IP 后名字仍能解析到新地址。
// 这两段都不依赖 Docker，go run main.go 即可跑，用来建立直觉。
package main

import "fmt"

// volume 模拟命名卷：它活在容器之外，容器删了它还在。
type volume struct {
	data map[string]string
}

// container 模拟一个容器：可写层 layer 是自己的，vol 指向外部卷。
type container struct {
	name  string
	layer map[string]string // 可写层，随容器消失
	vol   *volume          // 挂进来的卷，与容器生命周期解耦
}

// write 模拟写文件：path 以 /data/ 开头落卷，否则落可写层。
func (c *container) write(path, value string) {
	if len(path) >= 6 && path[:6] == "/data/" {
		c.vol.data[path] = value
	} else {
		c.layer[path] = value
	}
}

// recreate 模拟删容器再建一个挂同一个卷的新容器：layer 清空，vol 保留。
func recreate(old *container) *container {
	return &container{name: "new-" + old.name, layer: map[string]string{}, vol: old.vol}
}

// resolver 模拟 Service 名字解析：名字固定，后端 IP 换了，解析结果跟着换。
type resolver struct {
	service string
	ip      string
}

func (r *resolver) resolve(name string) string {
	if name == r.service {
		return r.ip
	}
	return "<unknown>"
}

func main() {
	vol := &volume{data: map[string]string{}}
	c1 := &container{name: "db-1", layer: map[string]string{}, vol: vol}
	c1.write("/data/persist.txt", "卷里的数据")
	c1.write("/tmp/cache.txt", "可写层数据")
	fmt.Println("原容器写两份数据：", c1.layer, "卷:", c1.vol.data)

	c2 := recreate(c1)
	fmt.Println("删容器重建后：可写层 =", c2.layer, " 卷 =", c2.vol.data)
	fmt.Println("  读 /data/persist.txt =", c2.vol.data["/data/persist.txt"])
	v, ok := c2.layer["/tmp/cache.txt"]
	fmt.Printf("  读 /tmp/cache.txt = %q (存在=%t)\n", v, ok)

	r := &resolver{service: "svc-web", ip: "10.244.1.7"}
	fmt.Println("名字解析：svc-web ->", r.resolve("svc-web"))
	r.ip = "10.244.1.9" // Pod 重建换 IP
	fmt.Println("Pod 换 IP 后：svc-web ->", r.resolve("svc-web"), " 调用方代码没改")
}
