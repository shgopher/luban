// 原理版：依赖倒置的最小可跑实现。
// 要点：接口由调用方（业务层）定义；实现方反过来满足它；组装点决定用哪个实现。
// 只用标准库，不依赖 MySQL / GORM / 短信网关。存储用真实文件，不用内存 map 冒充。
package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// ---- 业务层：它只认识自己定义的接口 ----

type User struct {
	ID    string `json:"id"`
	Phone string `json:"phone"`
	VIP   bool   `json:"vip"`
}

// UserRepo 是业务层提出的「需求」：能查手机号是否存在、能存一个用户。
// 签名里没有 *sql.DB、*gorm.DB、文件路径——业务层不关心数据存在哪。
type UserRepo interface {
	ExistsByPhone(ctx context.Context, phone string) (bool, error)
	Save(ctx context.Context, u *User) error
}

// SMS 是业务层提出的第二个需求：能发一条文本。
type SMS interface {
	Send(ctx context.Context, phone, msg string) error
}

// Clock 把「现在几点」也变成可替换的依赖，边界时间才能被测试。
type Clock interface {
	Now() time.Time
}

type RegisterService struct {
	repo  UserRepo
	sms   SMS
	clock Clock
}

func NewRegisterService(repo UserRepo, sms SMS, clock Clock) *RegisterService {
	return &RegisterService{repo: repo, sms: sms, clock: clock}
}

var ErrPhoneTaken = errors.New("手机号已注册")

// Register 是业务规则：格式校验 → 查重 → 建用户 → 保存 → 发通知。
// 注意它从头到尾没有出现「文件」「HTTP」「MySQL」这些词。
func (s *RegisterService) Register(ctx context.Context, phone string) (*User, error) {
	if !strings.HasPrefix(phone, "1") || len(phone) != 11 {
		return nil, errors.New("手机号格式不对")
	}
	taken, err := s.repo.ExistsByPhone(ctx, phone)
	if err != nil {
		return nil, fmt.Errorf("查重失败: %w", err)
	}
	if taken {
		return nil, ErrPhoneTaken
	}
	u := &User{ID: "U" + s.clock.Now().Format("150405") + "-" + phone[len(phone)-4:], Phone: phone}
	if err := s.repo.Save(ctx, u); err != nil {
		return nil, fmt.Errorf("保存用户失败: %w", err)
	}
	msg := "欢迎注册"
	if u.VIP {
		msg = "欢迎注册，VIP 专属客服已就绪"
	}
	// 短信失败不回滚注册：这是业务策略，由用例决定，不由 SMS 实现吞掉错误。
	if err := s.sms.Send(ctx, phone, msg); err != nil {
		return u, fmt.Errorf("用户已创建，但欢迎短信失败: %w", err)
	}
	return u, nil
}

// ---- 实现层：只有它们认识具体技术 ----

// fileUserRepo 把用户追加到真实文件里（JSON Lines）。它不是内存 map。
type fileUserRepo struct{ path string }

func (r *fileUserRepo) ExistsByPhone(_ context.Context, phone string) (bool, error) {
	f, err := os.Open(r.path)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		var u User
		if err := json.Unmarshal(sc.Bytes(), &u); err != nil {
			return false, err
		}
		if u.Phone == phone {
			return true, nil
		}
	}
	return false, sc.Err()
}

func (r *fileUserRepo) Save(_ context.Context, u *User) error {
	f, err := os.OpenFile(r.path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return err
	}
	defer f.Close()
	return json.NewEncoder(f).Encode(u)
}

// failingRepo 是第二个实现：保存一定失败。换它时业务代码一行都不改。
type failingRepo struct{ err error }

func (r *failingRepo) ExistsByPhone(context.Context, string) (bool, error) { return false, nil }
func (r *failingRepo) Save(context.Context, *User) error                   { return r.err }

// fileSMS 把发出去的短信追加到真实文件，便于读者核对。
type fileSMS struct{ path string }

func (s *fileSMS) Send(_ context.Context, phone, msg string) error {
	f, err := os.OpenFile(s.path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = fmt.Fprintf(f, "%s:%s\n", phone, msg)
	return err
}

type fixedClock struct{ t time.Time }

func (c fixedClock) Now() time.Time { return c.t }

func readLines(path string) []string {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	return strings.Split(strings.TrimSpace(string(b)), "\n")
}

func main() {
	dir, err := os.MkdirTemp("", "dip-26.2-")
	if err != nil {
		panic(err)
	}
	defer os.RemoveAll(dir)

	repoPath := filepath.Join(dir, "users.jsonl")
	smsPath := filepath.Join(dir, "sms.log")
	clock := fixedClock{t: time.Date(2026, 10, 24, 16, 0, 0, 0, time.UTC)}

	// 组装点：只有这一行知道「用哪个实现」。
	svc := NewRegisterService(&fileUserRepo{path: repoPath}, &fileSMS{path: smsPath}, clock)

	u, err := svc.Register(context.Background(), "13800000001")
	fmt.Printf("① 注册成功：user=%+v err=%v\n", u, err)
	_, err = svc.Register(context.Background(), "13800000001")
	fmt.Printf("② 重复注册：err=%v\n", err)
	_, err = svc.Register(context.Background(), "abc")
	fmt.Printf("③ 格式错误：err=%v\n", err)
	fmt.Printf("④ 发出的短信：%v\n", readLines(smsPath))

	// 换实现：只改组装点的那一行，业务代码和接口一个字都不动。
	svc2 := NewRegisterService(&failingRepo{err: errors.New("磁盘只读")}, &fileSMS{path: smsPath}, clock)
	_, err = svc2.Register(context.Background(), "13800000002")
	fmt.Printf("⑤ 换实现后：err=%v\n", err)
	fmt.Printf("⑥ 用户文件行数：%d（⑤ 没有写进去）\n", len(readLines(repoPath)))
}
