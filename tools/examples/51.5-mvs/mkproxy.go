// mkproxy 生成一个标准 Go module 文件代理（GOPROXY=file:// 可直接用）。
// 目的：为 51.5「依赖治理」构造一份真实、可复现的依赖图，让 Go 工具链自己跑 MVS，
// 而不是用程序模拟版本选择。所有模块版本、依赖关系写死在下面 mods 里，可复跑。
//
// 用法：go run mkproxy.go [输出目录]   默认输出到 ./proxy
package main

import (
	"archive/zip"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

type V struct {
	ver   string
	gomod string
}
type M struct {
	path, pkg string
	vs        []V
}

// a v1.2.0 要 c@1.3.0；b v1.1.0 要 c@1.4.0、b v1.2.0 要 c@1.5.0。
// c 的三个版本都要 d@1.0.0。app 同时 require a、b，用来展示 c 取最大值。
var mods = []M{
	{path: "example.com/a", pkg: "a", vs: []V{
		{"v1.2.0", "module example.com/a\n\ngo 1.21\n\nrequire example.com/c v1.3.0\n"},
	}},
	{path: "example.com/b", pkg: "b", vs: []V{
		{"v1.1.0", "module example.com/b\n\ngo 1.21\n\nrequire example.com/c v1.4.0\n"},
		{"v1.2.0", "module example.com/b\n\ngo 1.21\n\nrequire example.com/c v1.5.0\n"},
	}},
	{path: "example.com/c", pkg: "c", vs: []V{
		{"v1.3.0", "module example.com/c\n\ngo 1.21\n\nrequire example.com/d v1.0.0\n"},
		{"v1.4.0", "module example.com/c\n\ngo 1.21\n\nrequire example.com/d v1.0.0\n"},
		{"v1.5.0", "module example.com/c\n\ngo 1.21\n\nrequire example.com/d v1.0.0\n"},
	}},
	{path: "example.com/d", pkg: "d", vs: []V{
		{"v1.0.0", "module example.com/d\n\ngo 1.21\n"},
	}},
}

// emit 按 Go module proxy 协议写一个版本的 .mod / .info / .zip。
func emit(base, path, pkg, ver, gomod string) error {
	dir := filepath.Join(base, path, "@v")
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, ver+".mod"), []byte(gomod), 0644); err != nil {
		return err
	}
	info := fmt.Sprintf(`{"Version":%q,"Time":"2024-01-01T00:00:00Z"}`, ver)
	if err := os.WriteFile(filepath.Join(dir, ver+".info"), []byte(info), 0644); err != nil {
		return err
	}
	zf, err := os.Create(filepath.Join(dir, ver+".zip"))
	if err != nil {
		return err
	}
	zw := zip.NewWriter(zf)
	prefix := path + "@" + ver + "/"
	for _, f := range []struct{ name, body string }{
		{"go.mod", gomod},
		{pkg + ".go", "package " + pkg + "\n"},
	} {
		w, err := zw.Create(prefix + f.name)
		if err != nil {
			zf.Close()
			return err
		}
		if _, err := w.Write([]byte(f.body)); err != nil {
			zf.Close()
			return err
		}
	}
	if err := zw.Close(); err != nil {
		zf.Close()
		return err
	}
	return zf.Close()
}

func main() {
	base := "proxy"
	if len(os.Args) > 1 {
		base = os.Args[1]
	}
	// 只重建本工具自己生成的 proxy 目录，不碰其它路径。
	if err := os.RemoveAll(base); err != nil {
		panic(err)
	}
	for _, m := range mods {
		var vers []string
		for _, v := range m.vs {
			if err := emit(base, m.path, m.pkg, v.ver, v.gomod); err != nil {
				panic(err)
			}
			vers = append(vers, v.ver)
		}
		sort.Strings(vers)
		dir := filepath.Join(base, m.path, "@v")
		if err := os.WriteFile(filepath.Join(dir, "list"), []byte(strings.Join(vers, "\n")+"\n"), 0644); err != nil {
			panic(err)
		}
	}
	fmt.Println("proxy ready:", base)
}
