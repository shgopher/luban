package main

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"time"

	clientv3 "go.etcd.io/etcd/client/v3"
)

// Config 是订单服务的三个参数。真实系统里它是一份 YAML/JSON，
// 这里用结构体是为了让「校验」和「应用」都能写出明确逻辑。
type Config struct {
	Version   string `json:"version"`
	TimeoutMS int    `json:"timeout_ms"`
	Retry     int    `json:"retry"`
	Feature   bool   `json:"feature_on"`
}

type Meta struct {
	Version  string `json:"version"`
	Operator string `json:"operator"`
	Note     string `json:"note"`
	At       string `json:"at"`
	SHA256   string `json:"sha256"`
}

type PublishResult struct {
	Version  string
	Revision int64
}

// Store 只做两件事：发布不可变版本、移动 current 指针。
type Store struct {
	cli *clientv3.Client
	app string
	env string
}

func (s *Store) base(group string) string {
	return fmt.Sprintf("/cfg/%s/%s/%s", s.app, s.env, group)
}

func (s *Store) currentKey(group string) string { return s.base(group) + "/current" }
func (s *Store) versionKey(group, ver string) string {
	return s.base(group) + "/versions/" + ver
}
func (s *Store) metaKey(group, ver string) string { return s.base(group) + "/meta/" + ver }

func validate(c Config) error {
	if c.TimeoutMS <= 0 {
		return fmt.Errorf("timeout_ms=%d 必须大于 0", c.TimeoutMS)
	}
	if c.TimeoutMS > 60000 {
		return fmt.Errorf("timeout_ms=%d 超过上限 60000", c.TimeoutMS)
	}
	if c.Retry < 0 || c.Retry > 5 {
		return fmt.Errorf("retry=%d 必须在 0–5 之间", c.Retry)
	}
	return nil
}

// Publish 先做服务端校验，再用一个事务写「新版本 + 审计 + 指针」。
// 版本号来自一个只增不减的计数器：回滚只移动指针，版本号绝不复用，
// 否则回滚后再发布就会覆盖历史版本（本项目第一版就这样踩过）。
func (s *Store) Publish(ctx context.Context, group string, c Config, operator, note string) (PublishResult, error) {
	if err := validate(c); err != nil {
		return PublishResult{}, fmt.Errorf("发布被拒绝：%w", err)
	}
	return s.publish(ctx, group, c, operator, note)
}

func (s *Store) ForcePublish(ctx context.Context, group string, c Config, operator, note string) (PublishResult, error) {
	return s.publish(ctx, group, c, operator, note)
}

func (s *Store) seqKey(group string) string { return s.base(group) + "/seq" }

func (s *Store) publish(ctx context.Context, group string, c Config, operator, note string) (PublishResult, error) {
	for attempt := 0; attempt < 5; attempt++ {
		cur, err := s.cli.Get(ctx, s.currentKey(group))
		if err != nil {
			return PublishResult{}, err
		}
		seqr, err := s.cli.Get(ctx, s.seqKey(group))
		if err != nil {
			return PublishResult{}, err
		}
		var curMod, seqMod, seq int64
		if len(cur.Kvs) > 0 {
			curMod = cur.Kvs[0].ModRevision
		}
		if len(seqr.Kvs) > 0 {
			seqMod = seqr.Kvs[0].ModRevision
			seq, _ = strconv.ParseInt(string(seqr.Kvs[0].Value), 10, 64)
		}
		next := fmt.Sprintf("%06d", seq+1)
		c.Version = next
		raw, _ := json.Marshal(c)
		mraw, _ := json.Marshal(Meta{
			Version: next, Operator: operator, Note: note,
			At: time.Now().Format(time.RFC3339), SHA256: sha256hex(string(raw)),
		})
		resp, err := s.cli.Txn(ctx).
			If(clientv3.Compare(clientv3.ModRevision(s.currentKey(group)), "=", curMod),
				clientv3.Compare(clientv3.ModRevision(s.seqKey(group)), "=", seqMod)).
			Then(
				clientv3.OpPut(s.seqKey(group), strconv.FormatInt(seq+1, 10)),
				clientv3.OpPut(s.versionKey(group, next), string(raw)),
				clientv3.OpPut(s.metaKey(group, next), string(mraw)),
				clientv3.OpPut(s.currentKey(group), next),
			).Commit()
		if err != nil {
			return PublishResult{}, err
		}
		if resp.Succeeded {
			return PublishResult{Version: next, Revision: resp.Header.Revision}, nil
		}
	}
	return PublishResult{}, fmt.Errorf("连续 5 次并发冲突，发布失败，请重试")
}

// Rollback 把 current 指回一个已存在的旧版本；内容不重写，版本不可变。
func (s *Store) Rollback(ctx context.Context, group, target string) (int64, error) {
	cur, err := s.cli.Get(ctx, s.currentKey(group))
	if err != nil {
		return 0, err
	}
	if len(cur.Kvs) == 0 {
		return 0, fmt.Errorf("没有 current 指针")
	}
	oldRev := cur.Kvs[0].ModRevision
	if _, err := s.cli.Get(ctx, s.versionKey(group, target)); err != nil {
		return 0, err
	}
	resp, err := s.cli.Txn(ctx).
		If(clientv3.Compare(clientv3.ModRevision(s.currentKey(group)), "=", oldRev)).
		Then(clientv3.OpPut(s.currentKey(group), target)).Commit()
	if err != nil {
		return 0, err
	}
	if !resp.Succeeded {
		return 0, fmt.Errorf("回滚冲突：current 已被别人改动")
	}
	return resp.Header.Revision, nil
}

func (s *Store) History(ctx context.Context, group string) ([]Meta, error) {
	rr, err := s.cli.Get(ctx, s.base(group)+"/meta/", clientv3.WithPrefix())
	if err != nil {
		return nil, err
	}
	out := make([]Meta, 0, len(rr.Kvs))
	for _, kv := range rr.Kvs {
		var m Meta
		_ = json.Unmarshal(kv.Value, &m)
		out = append(out, m)
	}
	return out, nil
}
