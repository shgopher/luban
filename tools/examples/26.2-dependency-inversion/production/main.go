// 生产版：真实 MySQL 8.0 + GORM + 真实 HTTP 短信网关。
// 业务层代码与原理版逐字相同，只有组装点换成 gorm 实现和 http 实现。
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// ---- 业务层：与 principle/main.go 完全一致，没有出现 gorm / http ----

type User struct {
	ID    string `gorm:"primaryKey;size:32" json:"id"`
	Phone string `gorm:"size:20;index" json:"phone"`
	VIP   bool   `json:"vip"`
}

type UserRepo interface {
	ExistsByPhone(ctx context.Context, phone string) (bool, error)
	Save(ctx context.Context, u *User) error
}

type SMS interface {
	Send(ctx context.Context, phone, msg string) error
}

type Clock interface{ Now() time.Time }

type RegisterService struct {
	repo  UserRepo
	sms   SMS
	clock Clock
}

func NewRegisterService(repo UserRepo, sms SMS, clock Clock) *RegisterService {
	return &RegisterService{repo: repo, sms: sms, clock: clock}
}

var ErrPhoneTaken = errors.New("手机号已注册")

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
	if err := s.sms.Send(ctx, phone, msg); err != nil {
		return u, fmt.Errorf("用户已创建，但欢迎短信失败: %w", err)
	}
	return u, nil
}

// ---- 实现层：gormUserRepo 是唯一认识 *gorm.DB 的地方 ----

type gormUserRepo struct{ db *gorm.DB }

func (r *gormUserRepo) ExistsByPhone(ctx context.Context, phone string) (bool, error) {
	var n int64
	// 这就是读者熟悉的 db.Where(...).Find(...) 的 Count 版本。
	res := r.db.WithContext(ctx).Model(&User{}).Where("phone = ?", phone).Count(&n)
	return n > 0, res.Error
}

func (r *gormUserRepo) Save(ctx context.Context, u *User) error {
	return r.db.WithContext(ctx).Create(u).Error
}

// httpSMS 通过真实 HTTP POST 调网关，网关端口/超时都是配置。
type httpSMS struct {
	endpoint string
	client   *http.Client
}

func (s *httpSMS) Send(ctx context.Context, phone, msg string) error {
	body, _ := json.Marshal(map[string]string{"phone": phone, "msg": msg})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.endpoint+"/sms", bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := s.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("网关返回 %d: %s", resp.StatusCode, strings.TrimSpace(string(b)))
	}
	return nil
}

type fixedClock struct{ t time.Time }

func (c fixedClock) Now() time.Time { return c.t }

func main() {
	dsn := flag.String("dsn", "root:example@tcp(127.0.0.1:56396)/dip262?charset=utf8mb4&parseTime=True&loc=Local", "MySQL DSN")
	gateway := flag.String("gateway", "http://127.0.0.1:28080", "短信网关地址")
	fixed := flag.String("fixed-time", "2026-10-24T16:00:00Z", "固定业务时间，便于复跑")
	reset := flag.Bool("reset", false, "可退：删掉本演示写入的用户，不改表结构")
	dryRun := flag.Bool("dry-run", false, "只连库校验配置，不写任何数据")
	phone := flag.String("phone", "13800000001", "要注册的手机号")
	flag.Parse()

	db, err := gorm.Open(mysql.Open(*dsn), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		fmt.Fprintf(os.Stderr, "FATAL 连接数据库失败: %v\n", err)
		os.Exit(2)
	}
	sqlDB, err := db.DB()
	if err != nil {
		fmt.Fprintf(os.Stderr, "FATAL 取连接池失败: %v\n", err)
		os.Exit(2)
	}
	// 启动即校验：连不上库在这里就退，不等到请求进来才 panic。
	if err := sqlDB.Ping(); err != nil {
		fmt.Fprintf(os.Stderr, "FATAL Ping 失败: %v\n", err)
		os.Exit(2)
	}
	defer sqlDB.Close()

	if *reset {
		res := db.Exec("DELETE FROM users WHERE phone LIKE ?", "138%")
		fmt.Printf("可退：删除 %d 行（表结构未动）\n", res.RowsAffected)
		return
	}
	if err := db.AutoMigrate(&User{}); err != nil {
		fmt.Fprintf(os.Stderr, "FATAL 建表失败: %v\n", err)
		os.Exit(2)
	}
	if *dryRun {
		var n int64
		db.Model(&User{}).Count(&n)
		fmt.Printf("dry-run：连库成功，当前 users 共 %d 行，本次写入 0 行\n", n)
		return
	}

	t, err := time.Parse(time.RFC3339, *fixed)
	if err != nil {
		fmt.Fprintf(os.Stderr, "FATAL 固定时间格式错: %v\n", err)
		os.Exit(3)
	}

	// 组装点：整个程序只有这里知道「用 gorm 和 http」。
	svc := NewRegisterService(
		&gormUserRepo{db: db},
		&httpSMS{endpoint: *gateway, client: &http.Client{Timeout: 2 * time.Second}},
		fixedClock{t: t},
	)

	u, err := svc.Register(context.Background(), *phone)
	fmt.Printf("① 注册：user=%+v err=%v\n", u, err)
	_, err = svc.Register(context.Background(), *phone)
	fmt.Printf("② 重复注册：err=%v\n", err)
	_, err = svc.Register(context.Background(), "abc")
	fmt.Printf("③ 格式错误：err=%v\n", err)
}
