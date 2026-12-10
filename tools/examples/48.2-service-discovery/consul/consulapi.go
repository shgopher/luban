package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"time"
)

type consulAPI struct {
	base string
	hc   *http.Client // 普通请求：给一个硬超时
	wc   *http.Client // 阻塞查询：不给整体超时，由每次请求的 context 控制
}

func newConsulAPI(base string) *consulAPI {
	return &consulAPI{
		base: base,
		hc:   &http.Client{Timeout: 10 * time.Second},
		wc:   &http.Client{},
	}
}

// ping 只用来判断"注册中心现在通不通"，是自注册重连的依据。
func (c *consulAPI) ping() error {
	resp, err := c.hc.Get(c.base + "/v1/agent/self")
	if err != nil {
		return err
	}
	resp.Body.Close()
	return nil
}

func (c *consulAPI) register(body map[string]any) error {
	b, _ := json.Marshal(body)
	req, _ := http.NewRequest(http.MethodPut, c.base+"/v1/agent/service/register", bytes.NewReader(b))
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.hc.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		msg, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("register: %s %s", resp.Status, msg)
	}
	return nil
}

func (c *consulAPI) deregister(id string) error {
	req, _ := http.NewRequest(http.MethodPut, c.base+"/v1/agent/service/deregister/"+url.PathEscape(id), nil)
	resp, err := c.hc.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return fmt.Errorf("deregister: %s", resp.Status)
	}
	return nil
}

// passingList 是消费端真正要实现的东西：带上 index 做阻塞查询，服务端在变更或超时后才返回。
// passing=1 表示只要健康实例；已被判 critical 的实例从这里立刻消失，但仍然留在 catalog 里。
func (c *consulAPI) passingList(service string, index uint64, wait time.Duration) (addrs []string, newIndex uint64, err error) {
	u := fmt.Sprintf("%s/v1/health/service/%s?passing=1&index=%d&wait=%s",
		c.base, url.PathEscape(service), index, wait)
	// 阻塞查询的最坏耗时是 wait（服务端会加 0–wait/16 的抖动），再加上网络波动的余量。
	ctx, cancel := context.WithTimeout(context.Background(), wait+wait/16+5*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	resp, err := c.wc.Do(req)
	if err != nil {
		return nil, index, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, index, fmt.Errorf("health: %s", resp.Status)
	}
	if v := resp.Header.Get("X-Consul-Index"); v != "" {
		if n, e := strconv.ParseUint(v, 10, 64); e == nil {
			newIndex = n
		}
	}
	var entries []struct {
		Service struct {
			Address string
			Port    int
		}
	}
	if err := json.NewDecoder(resp.Body).Decode(&entries); err != nil {
		return nil, newIndex, err
	}
	for _, e := range entries {
		addrs = append(addrs, fmt.Sprintf("%s:%d", e.Service.Address, e.Service.Port))
	}
	return addrs, newIndex, nil
}

// catalogList 返回"目录里还有谁"，不管健康与否。它用来对比"目录里的实例"和"能用的实例"。
func (c *consulAPI) catalogList(service string) ([]string, error) {
	resp, err := c.hc.Get(c.base + "/v1/catalog/service/" + url.PathEscape(service))
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("catalog: %s", resp.Status)
	}
	var entries []struct {
		ServiceAddress string
		ServicePort    int
	}
	if err := json.NewDecoder(resp.Body).Decode(&entries); err != nil {
		return nil, err
	}
	var out []string
	for _, e := range entries {
		out = append(out, fmt.Sprintf("%s:%d", e.ServiceAddress, e.ServicePort))
	}
	return out, nil
}

// checkStatus 读服务的检查状态，用来观察 passing → critical 的翻转时刻。
func (c *consulAPI) checkStatus(service string) (string, error) {
	resp, err := c.hc.Get(c.base + "/v1/health/checks/" + url.PathEscape(service))
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	var checks []struct {
		Status string
	}
	if err := json.NewDecoder(resp.Body).Decode(&checks); err != nil {
		return "", err
	}
	for _, ck := range checks {
		if ck.Status != "passing" {
			return ck.Status, nil
		}
	}
	if len(checks) == 0 {
		return "none", nil
	}
	return "passing", nil
}
