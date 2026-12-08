package main

import "fmt"

// ---------- 构造函数注入：依赖写在签名里 ----------

type Logger interface{ Log(string) }
type Repo interface {
	Find(id string) (string, error)
}

type OrderService struct {
	log  Logger
	repo Repo
}

func NewOrderService(log Logger, repo Repo) *OrderService {
	return &OrderService{log: log, repo: repo}
}

func (s *OrderService) Place(id string) (string, error) {
	s.log.Log("place " + id)
	return s.repo.Find(id)
}

type stdoutLog struct{ lines []string }

func (l *stdoutLog) Log(s string) { l.lines = append(l.lines, s) }

type memRepo map[string]string

func (r memRepo) Find(id string) (string, error) {
	if v, ok := r[id]; ok {
		return v + " ok", nil
	}
	return "", fmt.Errorf("order %s not found", id)
}

// ---------- 教学用最小容器：只为看清「容器版」的报错长什么样 ----------
// 用 map 存已构造的实例，按注册顺序装配。真实容器（dig / fx）用反射，
// 但失败信息的形态是一样的：一条运行时错误，指不到具体哪一行。
type container struct {
	ctors []func(c *container) error
	vals  map[string]any
}

func (c *container) Provide(fn func(c *container) error) {
	c.ctors = append(c.ctors, fn)
}

func (c *container) get(key string) (any, error) {
	v, ok := c.vals[key]
	if !ok {
		return nil, fmt.Errorf("no provider found for %s", key)
	}
	return v, nil
}

func (c *container) build() error {
	c.vals = map[string]any{}
	for i, ctor := range c.ctors {
		if err := ctor(c); err != nil {
			return fmt.Errorf("provider #%d: %w", i, err)
		}
	}
	return nil
}

// newContainerOrderService 是「容器版」的装配：依赖关系藏在字符串 key 里，
// 改一个构造函数的参数，编译期不会报错。
func newContainerOrderService() (*OrderService, error) {
	c := &container{}
	c.Provide(func(c *container) error {
		c.vals["log"] = &stdoutLog{}
		return nil
	})
	c.Provide(func(c *container) error {
		v, err := c.get("repo") // 故意写错 key：模拟「忘了注册 repo」
		if err != nil {
			return err
		}
		c.vals["repo"] = v
		return nil
	})
	c.Provide(func(c *container) error {
		lg, err := c.get("log")
		if err != nil {
			return err
		}
		rp, err := c.get("repo")
		if err != nil {
			return err
		}
		c.vals["svc"] = NewOrderService(lg.(Logger), rp.(Repo))
		return nil
	})
	if err := c.build(); err != nil {
		return nil, err
	}
	v, _ := c.get("svc")
	return v.(*OrderService), nil
}
