// 生产版设备端代理：从 nginx 静态源拉取「已签名的清单 + 固件」，做断点续传、
// 验签、SHA256 校验与 A/B 状态落盘。它不负责把镜像真正写进 flash（那是 bootloader 的事）。
package main

import (
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	ota "github.com/shgopher/luban/tools/examples/69.5-ota"
)

type signedManifest struct {
	Manifest  ota.Manifest `json:"manifest"`
	Signature string       `json:"signature"`
}

func keyPair() (ed25519.PublicKey, ed25519.PrivateKey) {
	seed := make([]byte, ed25519.SeedSize)
	for i := range seed {
		seed[i] = 7
	}
	priv := ed25519.NewKeyFromSeed(seed)
	return priv.Public().(ed25519.PublicKey), priv
}

func writeJSON(path string, v any) {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		panic(err)
	}
	if err := os.WriteFile(path, b, 0o644); err != nil {
		panic(err)
	}
}

func copyFile(src, dst string) {
	in, err := os.Open(src)
	if err != nil {
		panic(err)
	}
	defer in.Close()
	out, err := os.Create(dst)
	if err != nil {
		panic(err)
	}
	defer out.Close()
	if _, err := io.Copy(out, in); err != nil {
		panic(err)
	}
}

// gen：生成确定性固件、签名清单，以及给失败路径用的「签名合法但指向坏包」清单。
func cmdGen(args []string) error {
	fs := flag.NewFlagSet("gen", flag.ExitOnError)
	web := fs.String("web", "", "静态源根目录（nginx 的 root）")
	prefix := fs.String("prefix", "", "子路径前缀，例如 norange")
	base := fs.String("base", "http://luban695-nginx:8080", "清单里固件的访问基地址")
	version := fs.String("version", "2.3.0", "固件版本")
	size := fs.Int("size", 262144, "固件大小")
	fs.Parse(args)
	if *web == "" {
		return errors.New("必须指定 -web")
	}
	dir := filepath.Join(*web, *prefix, "fw", *version)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	fw := ota.Firmware(*size)
	if err := os.WriteFile(filepath.Join(dir, "fw.bin"), fw, 0o644); err != nil {
		return err
	}
	_, priv := keyPair()
	baseURL := strings.TrimRight(*base, "/")
	m := ota.Manifest{
		Product: "gw-x1", HwRev: "A", Version: *version,
		Size: int64(len(fw)), SHA256: sha256Hex(fw),
		URL:      baseURL + "/fw/" + *version + "/fw.bin",
		NotAfter: 1893456000, Rollback: "2.2.9",
	}
	sig, err := ota.Sign(priv, m)
	if err != nil {
		return err
	}
	writeJSON(filepath.Join(dir, "manifest.json"), signedManifest{m, sig})

	bad := m
	bad.URL = baseURL + "/fw/" + *version + "/fw.bad.bin"
	sigBad, err := ota.Sign(priv, bad)
	if err != nil {
		return err
	}
	writeJSON(filepath.Join(dir, "manifest.badfw.json"), signedManifest{bad, sigBad})
	copyFile(filepath.Join(dir, "manifest.json"), filepath.Join(dir, "manifest.base.json"))

	fmt.Printf("生成固件：%s (%d B) sha256=%s\n", filepath.Join(dir, "fw.bin"), len(fw), m.SHA256)
	fmt.Printf("签发清单：product=%s hw_rev=%s version=%s size=%d not_after=%d url=%s\n",
		m.Product, m.HwRev, m.Version, m.Size, m.NotAfter, m.URL)
	return nil
}

func sha256Hex(b []byte) string {
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}

func loadState(path string) ota.State {
	st := ota.State{Active: ota.SlotA, Version: "2.2.9"}
	if b, err := os.ReadFile(path); err == nil {
		_ = json.Unmarshal(b, &st)
	}
	return st
}

func saveState(path string, st ota.State) {
	b, err := json.Marshal(st)
	if err != nil {
		panic(err)
	}
	if err := os.WriteFile(path, b, 0o644); err != nil {
		panic(err)
	}
}

// download：可退（/pause）→ 拉清单验签 → 断点续传 → 校验 → 暂存到备用分区。
func cmdDownload(args []string) error {
	fs := flag.NewFlagSet("download", flag.ExitOnError)
	base := fs.String("base", "http://luban695-nginx:8080", "静态源基地址")
	version := fs.String("version", "2.3.0", "要升级到的版本目录")
	manifestName := fs.String("manifest", "manifest.json", "清单文件名")
	product := fs.String("product", "gw-x1", "本机产品型号")
	hwRev := fs.String("hw-rev", "A", "本机硬件版本")
	current := fs.String("current", "2.2.9", "本机当前版本")
	statePath := fs.String("state", "state.json", "设备状态文件")
	destDir := fs.String("dest", ".", "固件落盘目录")
	interrupt := fs.Int64("interrupt-after", 0, "模拟断网：读到该字节数后中断；0=不中断")
	now := fs.Int64("now", 0, "校验清单时效用的时间戳；0=当前时间")
	fs.Parse(args)

	baseURL := strings.TrimRight(*base, "/")

	// 可退：服务端存在 /pause 就整批暂停，设备不下载也不刷写。
	if resp, err := http.Get(baseURL + "/pause"); err == nil {
		resp.Body.Close()
		if resp.StatusCode == http.StatusOK {
			fmt.Println("批次已暂停：服务端 /pause 存在，跳过本次升级")
			return nil
		}
	}

	manifestURL := baseURL + "/fw/" + *version + "/" + *manifestName
	resp, err := http.Get(manifestURL)
	if err != nil {
		return fmt.Errorf("拉取清单失败：%w", err)
	}
	body, err := io.ReadAll(resp.Body)
	resp.Body.Close()
	if err != nil {
		return err
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("拉取清单失败：HTTP %d", resp.StatusCode)
	}
	var sm signedManifest
	if err := json.Unmarshal(body, &sm); err != nil {
		return fmt.Errorf("清单不是合法 JSON：%w", err)
	}
	nowUnix := *now
	if nowUnix == 0 {
		nowUnix = time.Now().Unix()
	}
	pub, _ := keyPair()
	if err := ota.VerifyForDevice(pub, sm.Manifest, sm.Signature, *product, *hwRev, *current, nowUnix); err != nil {
		return fmt.Errorf("清单校验失败：%w", err)
	}
	fmt.Printf("清单校验通过：product=%s hw_rev=%s version=%s size=%d not_after=%d\n",
		sm.Manifest.Product, sm.Manifest.HwRev, sm.Manifest.Version, sm.Manifest.Size, sm.Manifest.NotAfter)

	st := loadState(*statePath)
	if err := os.MkdirAll(*destDir, 0o755); err != nil {
		return err
	}
	dest := filepath.Join(*destDir, "fw.bin")
	dl := &ota.Downloader{InterruptAt: *interrupt}
	dst, ferr := dl.Fetch(context.Background(), sm.Manifest, dest)
	fmt.Printf("HTTP 请求 %d 次，状态码=%v，ResumedFrom=%d，本次拉取 %d/%d B，Truncated=%v，Saw416=%v\n",
		dst.Requests, dst.StatusCodes, dst.ResumedFrom, dst.Fetched, dst.TotalBytes, dst.Truncated, dst.Saw416)
	if ferr != nil {
		if errors.Is(ferr, ota.ErrInterrupted) {
			return fmt.Errorf("下载中断：.part 已落盘 %d B，下次从该偏移续传（%v）", dst.Fetched, ferr)
		}
		return fmt.Errorf("下载/校验失败：%w", ferr)
	}
	fmt.Println("固件校验通过：SHA256 与清单一致，.part 已原子改名为正式文件")

	to := ota.SlotB
	if st.Active == ota.SlotB {
		to = ota.SlotA
	}
	if err := st.Stage(to, sm.Manifest.Version); err != nil {
		return err
	}
	saveState(*statePath, st)
	fmt.Printf("已暂存到备用分区 %s：active=%s 旧版本=%s pending=%s 新版本=%s attempts=%d\n",
		to, st.Active, st.PrevVersion, st.Pending, st.Version, st.BootAttempts)
	return nil
}

// boot：模拟 bootloader 的试启动结果；连续失败 max 次回滚，成功则提交。
func cmdBoot(args []string) error {
	fs := flag.NewFlagSet("boot", flag.ExitOnError)
	statePath := fs.String("state", "state.json", "设备状态文件")
	result := fs.String("result", "ok", "ok 或 fail")
	max := fs.Int("max", 2, "回滚前允许的最大试启动次数")
	fs.Parse(args)
	st := loadState(*statePath)
	if st.Pending == "" {
		fmt.Printf("没有待启动分区（active=%s version=%s），无需试启动\n", st.Active, st.Version)
		return nil
	}
	if *result == "ok" {
		st.MarkBootOK()
		saveState(*statePath, st)
		fmt.Printf("启动成功并提交：active=%s version=%s pending=%q attempts=%d\n",
			st.Active, st.Version, st.Pending, st.BootAttempts)
		return nil
	}
	rolled := st.MarkBootFailed(*max)
	saveState(*statePath, st)
	if rolled {
		fmt.Printf("启动失败并回滚：active=%s version=%s pending=%q attempts=%d\n",
			st.Active, st.Version, st.Pending, st.BootAttempts)
	} else {
		fmt.Printf("启动失败（%d/%d）：active=%s pending=%s attempts=%d\n",
			st.BootAttempts, *max, st.Active, st.Pending, st.BootAttempts)
	}
	return nil
}

// rollback：云端/人工触发的手动回滚（A/B 下只是把启动指针切回旧分区）。
func cmdRollback(args []string) error {
	fs := flag.NewFlagSet("rollback", flag.ExitOnError)
	statePath := fs.String("state", "state.json", "设备状态文件")
	fs.Parse(args)
	st := loadState(*statePath)
	if st.Active == ota.SlotA {
		fmt.Printf("当前已在 A 分区（version=%s），无需回滚\n", st.Version)
		return nil
	}
	oldActive, oldVersion := st.Active, st.Version
	st.Active = ota.SlotA
	st.Pending = ""
	st.BootAttempts = 0
	st.Version = st.PrevVersion
	st.PrevVersion = oldVersion
	saveState(*statePath, st)
	fmt.Printf("手动回滚：active=%s→%s version=%s→%s\n", oldActive, st.Active, oldVersion, st.Version)
	return nil
}

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "用法：device <gen|download|boot|rollback> [flags]")
		os.Exit(2)
	}
	var err error
	switch os.Args[1] {
	case "gen":
		err = cmdGen(os.Args[2:])
	case "download":
		err = cmdDownload(os.Args[2:])
	case "boot":
		err = cmdBoot(os.Args[2:])
	case "rollback":
		err = cmdRollback(os.Args[2:])
	default:
		fmt.Fprintf(os.Stderr, "未知子命令：%s\n", os.Args[1])
		os.Exit(2)
	}
	if err != nil {
		fmt.Printf("失败：%v\n", err)
		os.Exit(1)
	}
}
