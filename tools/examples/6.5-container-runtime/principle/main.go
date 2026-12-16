// 原理版：读一份 OCI runtime-spec 的 config.json，把「这条链最终按什么契约创建进程」打印出来。
// 关键点：程序不关心这份 config 是 runc 读还是别的运行时读——它只读契约本身。
// 这样就能看懂「换运行时 = 换一个能读同一份 config.json 的执行器，不换镜像」。
package main

import (
    "encoding/json"
    "fmt"
    "os"
)

// config 只取需要的几个字段，其余一律忽略——这正是运行时接口的窄边界。
type config struct {
    OCIVersion string `json:"ociVersion"`
    Process    struct {
        Args []string `json:"args"`
        Cwd  string   `json:"cwd"`
        User struct {
            UID uint32 `json:"uid"`
            GID uint32 `json:"gid"`
        } `json:"user"`
    } `json:"process"`
    Linux struct {
        Namespaces []struct {
            Type string `json:"type"`
        } `json:"namespaces"`
        CgroupsPath string `json:"cgroupsPath"`
        Seccomp     *struct {
            DefaultAction string `json:"defaultAction"`
        } `json:"seccomp"`
    } `json:"linux"`
}

func main() {
    if len(os.Args) < 2 {
        fmt.Fprintln(os.Stderr, "用法：parse-config <config.json>")
        os.Exit(2)
    }
    raw, err := os.ReadFile(os.Args[1])
    if err != nil {
        fmt.Fprintln(os.Stderr, "读文件失败：", err)
        os.Exit(1)
    }
    var c config
    if err := json.Unmarshal(raw, &c); err != nil {
        fmt.Fprintln(os.Stderr, "解析 config.json 失败：", err)
        os.Exit(1)
    }

    fmt.Println("ociVersion =", c.OCIVersion)
    fmt.Printf("process.args = %v  (cwd=%s uid=%d gid=%d)\n",
        c.Process.Args, c.Process.Cwd, c.Process.User.UID, c.Process.User.GID)
    fmt.Printf("namespaces(%d) =", len(c.Linux.Namespaces))
    for _, ns := range c.Linux.Namespaces {
        fmt.Printf(" %s", ns.Type)
    }
    fmt.Println()
    if c.Linux.CgroupsPath != "" {
        fmt.Println("cgroupsPath =", c.Linux.CgroupsPath)
    } else {
        fmt.Println("cgroupsPath = (空，由运行时决定)")
    }
    if c.Linux.Seccomp != nil {
        fmt.Println("seccomp.defaultAction =", c.Linux.Seccomp.DefaultAction)
    }
    // 同一份契约交给任何运行时，上面的输出都一样——这就是「不换镜像」的根据。
}
