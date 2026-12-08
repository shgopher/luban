package main

// Node 是组合模式的统一节点：叶子与容器实现同一接口。
type Node interface {
	Name() string
	Size() int
}

type file struct {
	name string
	size int
}

func (f *file) Name() string { return f.name }
func (f *file) Size() int    { return f.size }

type dir struct {
	name     string
	children []Node
}

func (d *dir) Name() string  { return d.name }
func (d *dir) Add(n ...Node) { d.children = append(d.children, n...) }

// Size 递归聚合：容器不需要知道子节点是文件还是目录。
func (d *dir) Size() int {
	t := 0
	for _, c := range d.children {
		t += c.Size()
	}
	return t
}

func demoTree() *dir {
	root := &dir{name: "/"}
	etc := &dir{name: "etc"}
	etc.Add(&file{"nginx.conf", 4096}, &file{"hosts", 220})
	root.Add(&file{"vmlinuz", 12 << 20}, etc)
	return root
}
