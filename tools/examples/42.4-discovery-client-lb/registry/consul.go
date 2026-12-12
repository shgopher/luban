package registry

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// Consul 用 HTTP API，不引入 SDK：注册用 PUT，发现用 blocking query（长轮询）。
type Consul struct {
	base       string
	client     *http.Client // 普通查询：500ms 超时
	longClient *http.Client // blocking query：7s 超时，比 wait=5s 长
}

func NewConsul(base string) (*Consul, error) {
	c := &Consul{base: strings.TrimRight(base, "/"),
		client:     &http.Client{Timeout: 500 * time.Millisecond},
		longClient: &http.Client{Timeout: 7 * time.Second}}
	resp, err := c.client.Get(c.base + "/v1/status/leader")
	if err != nil {
		return nil, fmt.Errorf("consul %s 不可达: %w", base, err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if len(bytes.TrimSpace(body)) == 0 {
		return nil, fmt.Errorf("consul %s 还没有 leader", base)
	}
	return c, nil
}

func (c *Consul) Name() string { return "Consul v1.20.5 (HTTP check + blocking query)" }

func (c *Consul) Register(ctx context.Context, b Backend) (func() error, error) {
	_, portStr, err := net.SplitHostPort(b.Addr)
	if err != nil {
		return nil, err
	}
	port, err := strconv.Atoi(portStr)
	if err != nil {
		return nil, err
	}
	host, _, _ := net.SplitHostPort(b.Addr)
	id := "orders-" + strings.ReplaceAll(b.Addr, ":", "-")
	checkID := "service:" + id
	// TTL 检查由服务进程主动上报，绕开容器到宿主端口的网络差异；
	// 进程被 kill -9 后不再上报，TTL 到期即 critical，这正是要复现的窗口。
	stop := make(chan struct{})
	payload := map[string]any{
		"Name":    ServiceName,
		"ID":      id,
		"Address": host,
		"Port":    port,
		"Meta": map[string]string{
			"delay_ms": strconv.Itoa(b.DelayMS),
			"zone":     b.Zone,
		},
		"Check": map[string]any{
			"CheckID":                        checkID,
			"Name":                           "service TTL",
			"Status":                         "passing",
			"TTL":                            fmt.Sprintf("%ds", LeaseTTL),
			"DeregisterCriticalServiceAfter": fmt.Sprintf("%ds", LeaseTTL),
		},
	}
	body, _ := json.Marshal(payload)
	req, _ := http.NewRequestWithContext(ctx, http.MethodPut, c.base+"/v1/agent/service/register", bytes.NewReader(body))
	resp, err := c.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("consul register: %s", resp.Status)
	}
	go func() {
		ticker := time.NewTicker(2 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-stop:
				return
			case <-ticker.C:
				req, _ := http.NewRequest(http.MethodPut, c.base+"/v1/agent/check/pass/"+checkID, nil)
				resp, err := c.client.Do(req)
				if err == nil {
					_ = resp.Body.Close()
				}
			}
		}
	}()
	unregister := func() error {
		close(stop)
		req, _ := http.NewRequest(http.MethodPut, c.base+"/v1/agent/service/deregister/"+id, nil)
		r, err := c.client.Do(req)
		if err != nil {
			return err
		}
		defer r.Body.Close()
		return nil
	}
	return unregister, nil
}

type consulService struct {
	Service struct {
		ID      string            `json:"ID"`
		Address string            `json:"Address"`
		Port    int               `json:"Port"`
		Meta    map[string]string `json:"Meta"`
	} `json:"Service"`
}

func (c *Consul) list(ctx context.Context, index string, wait string) ([]Backend, string, error) {
	url := c.base + "/v1/health/service/" + ServiceName + "?passing=true"
	if index != "" {
		url += "&index=" + index + "&wait=" + wait
	}
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	client := c.client
	if wait != "" {
		client = c.longClient
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, index, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, index, fmt.Errorf("consul list: %s", resp.Status)
	}
	var services []consulService
	if err := json.NewDecoder(resp.Body).Decode(&services); err != nil {
		return nil, index, err
	}
	out := make([]Backend, 0, len(services))
	for _, s := range services {
		delay, _ := strconv.Atoi(s.Service.Meta["delay_ms"])
		out = append(out, Backend{
			Addr:    net.JoinHostPort(s.Service.Address, strconv.Itoa(s.Service.Port)),
			DelayMS: delay,
			Zone:    s.Service.Meta["zone"],
		})
	}
	Sort(out)
	return out, resp.Header.Get("X-Consul-Index"), nil
}

func (c *Consul) List(ctx context.Context) ([]Backend, error) {
	bs, _, err := c.list(ctx, "", "")
	return bs, err
}

func (c *Consul) Watch(ctx context.Context) <-chan View {
	ch := make(chan View, 16)
	go func() {
		defer close(ch)
		index := ""
		for {
			// blocking query：注册中心有变化或 5 秒超时才返回一次。
			longCtx, cancel := context.WithTimeout(ctx, 6*time.Second)
			bs, next, err := c.list(longCtx, index, "5s")
			cancel()
			if err == nil && next != "" {
				index = next
			}
			ch <- View{Backends: bs, Err: err, Source: "consul blocking query"}
			if err != nil {
				select {
				case <-ctx.Done():
					return
				case <-time.After(500 * time.Millisecond):
				}
			}
		}
	}()
	return ch
}

func (c *Consul) Close() error { return nil }

var _ Registry = (*Consul)(nil)
