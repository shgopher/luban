package main

import "fmt"

// Store 是调用方依赖的窄接口：只有两个方法，够用就行。
type Store interface {
	Get(k string) (string, bool)
}

type memStore struct{ m map[string]string }

func (s *memStore) Get(k string) (string, bool) { v, ok := s.m[k]; return v, ok }

// NewStore 是工厂方法：返回接口，调用方拿不到具体类型。
func NewStore(kind string) Store {
	switch kind {
	case "mem":
		return &memStore{m: map[string]string{"a": "1"}}
	}
	panic("unknown store: " + kind)
}

// NewStoreConcrete 是对照组：返回具体类型。用途是看逃逸与内联的差别。
func NewStoreConcrete() *memStore { return &memStore{m: map[string]string{"a": "1"}} }

// 注册表版：扩展时不用改 switch，新增一种存储只需在自己的包里 Register。
type Factory func() Store

var registry = map[string]Factory{}

func Register(kind string, f Factory) { registry[kind] = f }

func Open(kind string) (Store, error) {
	f, ok := registry[kind]
	if !ok {
		return nil, fmt.Errorf("未注册的 store: %s", kind)
	}
	return f(), nil
}

func init() {
	Register("mem", func() Store { return &memStore{m: map[string]string{"a": "1"}} })
}
