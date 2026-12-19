// Package ota 演示固件升级的三件保命事：清单签名、断点续传、A/B 回滚。
// 不实现真正的镜像刷写（依赖设备 bootloader），只做云端能控制、且能测试的部分。
package ota

import (
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"
)

// Manifest 是「一句话把固件钉死」的东西：哪个产品、哪个版本、多大、哈希多少、从哪下。
// 注意：签名覆盖的是 Manifest 的规范序列化，不覆盖固件本体；固件本体由 SHA256 钉住。
type Manifest struct {
	Product  string `json:"product"`
	HwRev    string `json:"hw_rev"` // 硬件版本：A 型号固件不能推给 B 型号
	Version  string `json:"version"`
	Size     int64  `json:"size"`
	SHA256   string `json:"sha256"`
	URL      string `json:"url"`
	NotAfter int64  `json:"not_after"`             // 清单过期时间，防多年后重放旧签名
	Rollback string `json:"rollback_to,omitempty"` // 失败时回到哪个版本
}

// Firmware 生成确定性伪随机固件，保证每次运行的 SHA256 一致、文档里的回显可复现。
func Firmware(n int) []byte {
	b := make([]byte, n)
	x := uint32(0x9e3779b9)
	for i := range b {
		x ^= x << 13
		x ^= x >> 17
		x ^= x << 5
		b[i] = byte(x)
	}
	return b
}

func canonical(m Manifest) ([]byte, error) {
	// struct 字段顺序固定 + json.Marshal 不排序 map（这里没有 map），签名双方得到同一串字节。
	return json.Marshal(m)
}

func Sign(priv ed25519.PrivateKey, m Manifest) (string, error) {
	b, err := canonical(m)
	if err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(ed25519.Sign(priv, b)), nil
}

func Verify(pub ed25519.PublicKey, m Manifest, sigB64 string) error {
	sig, err := base64.StdEncoding.DecodeString(sigB64)
	if err != nil {
		return fmt.Errorf("签名不是合法 base64：%w", err)
	}
	b, err := canonical(m)
	if err != nil {
		return err
	}
	if !ed25519.Verify(pub, b, sig) {
		return errors.New("清单签名校验失败：拒绝升级")
	}
	return nil
}

// CompareVersion 按 x.y.z 逐段比较，返回 -1 / 0 / 1。
func CompareVersion(a, b string) int {
	pa, pb := strings.Split(a, "."), strings.Split(b, ".")
	for i := 0; i < 3; i++ {
		va, vb := 0, 0
		if i < len(pa) {
			va, _ = strconv.Atoi(pa[i])
		}
		if i < len(pb) {
			vb, _ = strconv.Atoi(pb[i])
		}
		if va < vb {
			return -1
		}
		if va > vb {
			return 1
		}
	}
	return 0
}

// VerifyForDevice 在验签之外补上设备侧必做的三步：绑定产品/硬件版本、检查清单时效、拒绝降级。
// Verify 只回答「签名有效」；漏了这三步，签名机制会被绕开。
func VerifyForDevice(pub ed25519.PublicKey, m Manifest, sigB64, product, hwRev, currentVersion string, nowUnix int64) error {
	if err := Verify(pub, m, sigB64); err != nil {
		return err
	}
	if m.Product != product {
		return fmt.Errorf("产品不匹配：清单 %s，本机 %s", m.Product, product)
	}
	if m.HwRev != hwRev {
		return fmt.Errorf("硬件版本不匹配：清单 %s，本机 %s", m.HwRev, hwRev)
	}
	if m.NotAfter > 0 && nowUnix > m.NotAfter {
		return fmt.Errorf("清单已过期（not_after=%d，当前=%d）", m.NotAfter, nowUnix)
	}
	if CompareVersion(m.Version, currentVersion) <= 0 {
		return fmt.Errorf("拒绝降级或重装：清单版本 %s 不高于当前 %s", m.Version, currentVersion)
	}
	return nil
}

var ErrInterrupted = errors.New("模拟网络中断")

type DownloadStat struct {
	TotalBytes  int64 // 固件总大小
	Fetched     int64 // 本次真正从网络读到的字节
	ResumedFrom int64 // 本次从哪个偏移续传（0 = 从头）
	Requests    int
	StatusCodes []int
	Truncated   bool // 服务端返回 200 时是否截断了旧 .part 重下
	Saw416      bool // 是否遇到 416 并从头重试
	Elapsed     time.Duration
}

// Downloader 做「先写 .part，校验通过再原子改名」：升级失败时旧固件始终可用。
type Downloader struct {
	Client      *http.Client
	InterruptAt int64 // 测试用：读到该字节数后主动断开，模拟断网；0 = 不中断
	Timeout     time.Duration
}

func (d *Downloader) Fetch(ctx context.Context, m Manifest, dest string) (DownloadStat, error) {
	st := DownloadStat{TotalBytes: m.Size}
	part := dest + ".part"
	if d.Client == nil {
		d.Client = &http.Client{Timeout: 30 * time.Second}
	}
	start := time.Now()
	defer func() { st.Elapsed = time.Since(start) }()

	var offset int64
	if fi, err := os.Stat(part); err == nil {
		offset = fi.Size()
	}
	if offset > m.Size { // 本地残留比目标还大：不可信，从头来
		os.Remove(part)
		offset = 0
	}
	// 已经下完：只做校验，不重新下载（掉电重试的关键优化）
	if offset == m.Size && m.Size > 0 {
		if err := verifyFile(part, m.SHA256); err == nil {
			return st, os.Rename(part, dest)
		}
		os.Remove(part)
		offset = 0
	}

	for attempt := 0; attempt < 2; attempt++ {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, m.URL, nil)
		if err != nil {
			return st, err
		}
		if offset > 0 {
			req.Header.Set("Range", fmt.Sprintf("bytes=%d-", offset))
		}
		st.ResumedFrom = offset
		resp, err := d.Client.Do(req)
		if err != nil {
			return st, err
		}
		st.Requests++
		st.StatusCodes = append(st.StatusCodes, resp.StatusCode)

		// 416：本地 .part 比服务端文件还大（常见于服务端换了更小的旧包）。
		// 删掉 .part 从头重试一次，不能拿越界偏移反复撞。
		if resp.StatusCode == http.StatusRequestedRangeNotSatisfiable && offset > 0 {
			resp.Body.Close()
			os.Remove(part)
			offset = 0
			st.ResumedFrom = 0
			st.Saw416 = true
			continue
		}

		var f *os.File
		switch resp.StatusCode {
		case http.StatusPartialContent: // 206：服务端支持断点续传
			f, err = os.OpenFile(part, os.O_WRONLY|os.O_APPEND, 0o644)
		case http.StatusOK: // 200：服务端忽略 Range，只能从头重下，必须截断否则文件会拼坏
			if offset > 0 {
				st.Truncated = true
			}
			offset = 0
			st.ResumedFrom = 0
			f, err = os.OpenFile(part, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o644)
		default:
			resp.Body.Close()
			return st, fmt.Errorf("下载失败：HTTP %d", resp.StatusCode)
		}
		if err != nil {
			resp.Body.Close()
			return st, err
		}

		limit := int64(-1)
		if d.InterruptAt > 0 {
			limit = d.InterruptAt
		}
		buf := make([]byte, 64*1024)
		var written int64
		for {
			n, rerr := resp.Body.Read(buf)
			if n > 0 {
				if limit >= 0 && written+int64(n) > limit {
					n = int(limit - written)
				}
				if n > 0 {
					if _, err := f.Write(buf[:n]); err != nil {
						f.Close()
						resp.Body.Close()
						st.Fetched = written
						return st, err
					}
					written += int64(n)
				}
				if limit >= 0 && written >= limit {
					f.Sync()
					f.Close()
					resp.Body.Close()
					st.Fetched = written
					return st, ErrInterrupted
				}
			}
			if rerr == io.EOF {
				break
			}
			if rerr != nil {
				f.Close()
				resp.Body.Close()
				st.Fetched = written
				return st, rerr
			}
		}
		if err := f.Sync(); err != nil {
			f.Close()
			resp.Body.Close()
			st.Fetched = written
			return st, err
		}
		f.Close()
		resp.Body.Close()
		st.Fetched = written
		if err := verifyFile(part, m.SHA256); err != nil {
			os.Remove(part)
			return st, err
		}
		if err := os.Rename(part, dest); err != nil {
			return st, err
		}
		return st, nil
	}
	return st, errors.New("下载失败：服务端连续返回 416")
}

func verifyFile(path, wantHex string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return err
	}
	got := hex.EncodeToString(h.Sum(nil))
	if subtle.ConstantTimeCompare([]byte(got), []byte(strings.ToLower(wantHex))) != 1 {
		return fmt.Errorf("固件 SHA256 不匹配：期望 %s…，实际 %s…", wantHex[:8], got[:8])
	}
	return nil
}

// ---- A/B 分区状态机：升级最怕的是「新固件起不来」，所以必须能自己回滚 ----

type Slot string

const (
	SlotA Slot = "A"
	SlotB Slot = "B"
)

type State struct {
	Active       Slot   `json:"active"`
	Pending      Slot   `json:"pending,omitempty"`
	BootAttempts int    `json:"boot_attempts"`
	Version      string `json:"version"`
	PrevVersion  string `json:"prev_version,omitempty"`
}

var (
	ErrNoPending = errors.New("没有待启动的分区")
	ErrSameSlot  = errors.New("不能把待升级分区设成当前分区")
)

// Stage 把新固件写到「非活动分区」，并标记待启动。此时活动分区与旧固件完全不动。
func (s *State) Stage(to Slot, version string) error {
	if to == s.Active {
		return ErrSameSlot
	}
	s.Pending = to
	s.BootAttempts = 0
	s.PrevVersion = s.Version
	s.Version = version
	return nil
}

// MarkBootOK：新固件起来了，提交。
func (s *State) MarkBootOK() {
	if s.Pending == "" {
		return
	}
	s.Active = s.Pending
	s.Pending = ""
	s.BootAttempts = 0
}

// MarkBootFailed：起不来就累计；达到阈值回滚到旧分区（旧固件一直在活动分区，回滚=改回指针）。
// 判据来自 bootloader 的「试启动次数」，不是云端的「升级失败次数」——云端连不上时设备也要能自救。
func (s *State) MarkBootFailed(maxAttempts int) (rolledBack bool) {
	if s.Pending == "" {
		return false
	}
	s.BootAttempts++
	if s.BootAttempts >= maxAttempts {
		s.Pending = ""
		s.BootAttempts = 0
		s.Version = s.PrevVersion
		return true
	}
	return false
}
