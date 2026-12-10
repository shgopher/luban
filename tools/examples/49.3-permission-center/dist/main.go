// 49.3 权限中心 · 分布式缓存一致性验证
//
// 控制面（seed / update）把 RBAC 策略写进 Redis，PUBLISH 变更通知；
// 两个 PDP 节点各自持有本地快照，靠三条链路换快照：
//  1. Pub/Sub 通知（最快，可能丢）
//  2. 200ms 版本轮询（轻量兜底）
//  3. 3s 无条件全量对账（最终兜底）
//
// 换快照一律“旁路构建成功再原子替换”，失败保留旧快照并告警。
package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/go-redis/redis/v8"
)

const (
	rowsKey    = "policy:rows"
	versionKey = "policy:version"
	channel    = "policy.changed"
)

// ---------------------------------------------------------------- policy

type Policy struct {
	Grants   map[string][]string `json:"grants"`   // role -> ["obj:act", ...]
	Bindings map[string][]string `json:"bindings"` // sub  -> ["role", ...]
}

// Snapshot 是不可变快照；换快照只换指针，判定永远读一个完整对象。
type Snapshot struct {
	Version  int64
	LoadedAt time.Time
	Rows     int
	Digest   string

	grants   map[string]map[string]struct{}
	bindings map[string][]string
}

func buildSnapshot(version int64, rows string) (*Snapshot, error) {
	var p Policy
	if err := json.Unmarshal([]byte(rows), &p); err != nil {
		return nil, fmt.Errorf("decode %s: %w", rowsKey, err)
	}
	if len(p.Grants) == 0 {
		return nil, errors.New("policy has no grants (refuse empty snapshot)")
	}
	s := &Snapshot{
		Version:  version,
		LoadedAt: time.Now(),
		Rows:     len(rows),
		grants:   make(map[string]map[string]struct{}, len(p.Grants)),
		bindings: make(map[string][]string, len(p.Bindings)),
	}
	sum := sha256.Sum256([]byte(rows))
	s.Digest = hex.EncodeToString(sum[:])[:12]

	for role, perms := range p.Grants {
		if strings.TrimSpace(role) == "" {
			return nil, errors.New("empty role name")
		}
		m := make(map[string]struct{}, len(perms))
		for _, perm := range perms {
			parts := strings.Split(perm, ":")
			if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
				return nil, fmt.Errorf("bad permission %q on role %q", perm, role)
			}
			m[perm] = struct{}{}
		}
		s.grants[role] = m
	}
	for sub, roles := range p.Bindings {
		if strings.TrimSpace(sub) == "" {
			return nil, errors.New("empty subject name")
		}
		for _, role := range roles {
			if _, ok := s.grants[role]; !ok {
				return nil, fmt.Errorf("binding %q references unknown role %q", sub, role)
			}
		}
		s.bindings[sub] = append([]string(nil), roles...)
	}
	return s, nil
}

func (s *Snapshot) Allowed(sub, obj, act string) bool {
	perm := obj + ":" + act
	for _, role := range s.bindings[sub] {
		if _, ok := s.grants[role][perm]; ok {
			return true
		}
	}
	return false
}

func (s *Snapshot) Age() time.Duration { return time.Since(s.LoadedAt) }

func loadPolicyFile(path string) (*Policy, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read seed policy %s: %w", path, err)
	}
	var p Policy
	if err := json.Unmarshal(b, &p); err != nil {
		return nil, fmt.Errorf("parse seed policy %s: %w", path, err)
	}
	if p.Grants == nil {
		p.Grants = map[string][]string{}
	}
	if p.Bindings == nil {
		p.Bindings = map[string][]string{}
	}
	return &p, nil
}

func normalizePolicy(p *Policy) {
	for role, perms := range p.Grants {
		seen := make(map[string]struct{}, len(perms))
		out := perms[:0]
		for _, perm := range perms {
			if _, ok := seen[perm]; ok {
				continue
			}
			seen[perm] = struct{}{}
			out = append(out, perm)
		}
		// 即使权限被撤空也保留角色键：绑定行可能还引用它，
		// 删掉角色会让整份快照校验失败（撤权变成“坏策略”）。
		sort.Strings(out)
		p.Grants[role] = out
	}
	for sub, roles := range p.Bindings {
		seen := make(map[string]struct{}, len(roles))
		out := roles[:0]
		for _, role := range roles {
			if _, ok := seen[role]; ok {
				continue
			}
			seen[role] = struct{}{}
			out = append(out, role)
		}
		if len(out) == 0 {
			delete(p.Bindings, sub)
			continue
		}
		sort.Strings(out)
		p.Bindings[sub] = out
	}
}

func marshalPolicy(p *Policy) (string, error) {
	normalizePolicy(p)
	b, err := json.MarshalIndent(p, "", "  ")
	if err != nil {
		return "", err
	}
	return string(b) + "\n", nil
}

// ---------------------------------------------------------------- redis helpers

var updateScript = redis.NewScript(`
local v = redis.call('INCR', KEYS[1])
redis.call('SET', KEYS[2], ARGV[1])
return v
`)

func newRedis(addr string) *redis.Client {
	return redis.NewClient(&redis.Options{
		Addr:         addr,
		DialTimeout:  2 * time.Second,
		ReadTimeout:  2 * time.Second,
		WriteTimeout: 2 * time.Second,
		PoolSize:     16,
	})
}

// loadSnapshot 用一条 MGET 读到同一时刻的 version + rows，再旁路构建。
// 即使构建失败也返回 version，方便日志定位是哪一版坏掉了。
func loadSnapshot(ctx context.Context, rdb *redis.Client) (*Snapshot, int64, string, error) {
	vals, err := rdb.MGet(ctx, versionKey, rowsKey).Result()
	if err != nil {
		return nil, 0, "", fmt.Errorf("mget: %w", err)
	}
	if len(vals) != 2 {
		return nil, 0, "", fmt.Errorf("mget returned %d values", len(vals))
	}
	if vals[0] == nil {
		return nil, 0, "", fmt.Errorf("%s missing", versionKey)
	}
	vs, ok := vals[0].(string)
	if !ok {
		return nil, 0, "", fmt.Errorf("%s is not a string", versionKey)
	}
	version, err := strconv.ParseInt(vs, 10, 64)
	if err != nil {
		return nil, 0, "", fmt.Errorf("bad %s=%q: %w", versionKey, vs, err)
	}
	rows, _ := vals[1].(string)
	snap, err := buildSnapshot(version, rows)
	if err != nil {
		return nil, version, rows, err
	}
	return snap, version, rows, nil
}

// commitPolicy 原子地“版本 +1 + 写 rows”，但不发布通知。
// 返回新版本，发布由调用方决定（便于在发布前打时间戳）。
func commitPolicy(ctx context.Context, rdb *redis.Client, rows string) (int64, error) {
	v, err := updateScript.Run(ctx, rdb, []string{versionKey, rowsKey}, rows).Int64()
	if err != nil {
		return 0, fmt.Errorf("commit: %w", err)
	}
	return v, nil
}

func publishVersion(ctx context.Context, rdb *redis.Client, version int64) error {
	return rdb.Publish(ctx, channel, strconv.FormatInt(version, 10)).Err()
}

func applyMutation(ctx context.Context, rdb *redis.Client, mutate func(*Policy) error) (int64, string, error) {
	rows, err := rdb.Get(ctx, rowsKey).Result()
	if err != nil {
		return 0, "", fmt.Errorf("read current rows: %w", err)
	}
	var p Policy
	if err := json.Unmarshal([]byte(rows), &p); err != nil {
		return 0, "", fmt.Errorf("current rows invalid: %w", err)
	}
	if p.Grants == nil {
		p.Grants = map[string][]string{}
	}
	if p.Bindings == nil {
		p.Bindings = map[string][]string{}
	}
	if err := mutate(&p); err != nil {
		return 0, "", err
	}
	newRows, err := marshalPolicy(&p)
	if err != nil {
		return 0, "", err
	}
	v, err := commitPolicy(ctx, rdb, newRows)
	if err != nil {
		return 0, "", err
	}
	return v, newRows, nil
}

func grantPerm(p *Policy, spec string) error {
	parts := strings.Split(spec, ":")
	if len(parts) != 3 || parts[0] == "" || parts[1] == "" || parts[2] == "" {
		return fmt.Errorf("-grant wants role:obj:act, got %q", spec)
	}
	role, perm := parts[0], parts[1]+":"+parts[2]
	p.Grants[role] = append(p.Grants[role], perm)
	return nil
}

func revokePerm(p *Policy, spec string) error {
	parts := strings.Split(spec, ":")
	if len(parts) != 3 || parts[0] == "" || parts[1] == "" || parts[2] == "" {
		return fmt.Errorf("-revoke wants role:obj:act, got %q", spec)
	}
	role, perm := parts[0], parts[1]+":"+parts[2]
	perms := p.Grants[role]
	out := perms[:0]
	for _, x := range perms {
		if x != perm {
			out = append(out, x)
		}
	}
	if len(out) == 0 {
		delete(p.Grants, role)
	} else {
		p.Grants[role] = out
	}
	return nil
}

// ---------------------------------------------------------------- PDP node

type Node struct {
	addr           string
	redisAddr      string
	rdb            *redis.Client
	pollEvery      time.Duration
	reconcileEvery time.Duration
	logger         *log.Logger

	snap       atomic.Value // *Snapshot
	subAlive   atomic.Bool
	checks     atomic.Int64
	reloadOK   atomic.Int64
	reloadFail atomic.Int64
	lastFailV  atomic.Int64
}

func newNode(addr, redisAddr string, poll, reconcile time.Duration, lg *log.Logger) *Node {
	return &Node{addr: addr, redisAddr: redisAddr, rdb: newRedis(redisAddr),
		pollEvery: poll, reconcileEvery: reconcile, logger: lg}
}

func (n *Node) logf(format string, args ...any) {
	n.logger.Printf("node=%s "+format, append([]any{n.addr}, args...)...)
}

func (n *Node) snapshotVersion() int64 {
	s, _ := n.snap.Load().(*Snapshot)
	if s == nil {
		return 0
	}
	return s.Version
}

// reload 是唯一的换快照入口：旁路 load → 成功才 Store，失败保留旧快照。
func (n *Node) reload(ctx context.Context, source string) {
	start := time.Now()
	snap, version, rows, err := loadSnapshot(ctx, n.rdb)
	if err != nil {
		n.reloadFail.Add(1)
		// 同一坏版本只告警一次，避免 200ms 轮询刷屏；下一次 update 或对账会重试。
		if version != 0 && version == n.lastFailV.Load() {
			return
		}
		if version != 0 {
			n.lastFailV.Store(version)
		}
		n.logf("event=snapshot_load_failed source=%s version=%d rows_bytes=%d err=%q action=keep_old_snapshot current_version=%d",
			source, version, len(rows), err.Error(), n.snapshotVersion())
		return
	}
	old := n.snapshotVersion()
	cur, _ := n.snap.Load().(*Snapshot)
	if version == old && source == "reconcile" && cur != nil && cur.Digest == snap.Digest {
		n.reloadOK.Add(1)
		n.logf("event=reconcile_ok source=reconcile version=%d changed=false checks=%d digest=%s took_ms=%.3f",
			version, n.checks.Load(), snap.Digest, msSince(start))
		return
	}
	n.snap.Store(snap)
	n.lastFailV.Store(0)
	n.reloadOK.Add(1)
	n.logf("event=snapshot_applied source=%s version=%d old_version=%d rows_bytes=%d digest=%s took_ms=%.3f",
		source, version, old, snap.Rows, snap.Digest, msSince(start))
}

func (n *Node) pollLoop(ctx context.Context) {
	if n.pollEvery <= 0 {
		n.logf("event=poll_disabled flag=-poll=0 fallback=notify+reconcile")
		return
	}
	t := time.NewTicker(n.pollEvery)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			v, err := n.rdb.Get(ctx, versionKey).Int64()
			if err != nil {
				n.logf("event=poll_error err=%q", err.Error())
				continue
			}
			if v > n.snapshotVersion() {
				n.logf("event=poll_version_newer local=%d remote=%d", n.snapshotVersion(), v)
				n.reload(ctx, "poll")
			}
		}
	}
}

func (n *Node) reconcileLoop(ctx context.Context) {
	if n.reconcileEvery <= 0 {
		n.logf("event=reconcile_disabled")
		return
	}
	t := time.NewTicker(n.reconcileEvery)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			n.reload(ctx, "reconcile") // 无条件全量，不看版本
		}
	}
}

func (n *Node) subscribeLoop(ctx context.Context) {
	ps := n.rdb.Subscribe(ctx, channel)
	defer ps.Close()
	n.subAlive.Store(true)
	n.logf("event=subscription_ready channel=%s", channel)
	for {
		msg, err := ps.ReceiveMessage(ctx)
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			n.subAlive.Store(false)
			// 刻意不在本 goroutine 里重订阅：真实系统里订阅 goroutine 死掉、
			// 重连退避过长都会造成“通知永久丢失”，正好用来验证兜底链路。
			n.logf("event=subscription_lost err=%q action=stop_resubscribe fallback=poll+reconcile", err.Error())
			return
		}
		v, _ := strconv.ParseInt(msg.Payload, 10, 64)
		n.logf("event=notify version=%d local=%d", v, n.snapshotVersion())
		if v > n.snapshotVersion() {
			n.reload(ctx, "notify")
		}
	}
}

type authzResp struct {
	Allowed       bool   `json:"allowed"`
	Version       int64  `json:"version"`
	Sub           string `json:"sub"`
	Obj           string `json:"obj"`
	Act           string `json:"act"`
	SnapshotAgeMS int64  `json:"snapshot_age_ms"`
	LatencyUS     int64  `json:"latency_us"`
}

type statusResp struct {
	Node           string `json:"node"`
	Version        int64  `json:"version"`
	SnapshotAgeMS  int64  `json:"snapshot_age_ms"`
	Digest         string `json:"digest"`
	Checks         int64  `json:"checks"`
	ReloadOK       int64  `json:"reload_ok"`
	ReloadFail     int64  `json:"reload_fail"`
	SubscriptionOK bool   `json:"subscription_ok"`
	PollEveryMS    int64  `json:"poll_every_ms"`
	ReconcileMS    int64  `json:"reconcile_every_ms"`
}

func (n *Node) handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/authz", func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		q := r.URL.Query()
		sub, obj, act := q.Get("sub"), q.Get("obj"), q.Get("act")
		if sub == "" || obj == "" || act == "" {
			http.Error(w, "sub, obj, act are required", http.StatusBadRequest)
			return
		}
		s, _ := n.snap.Load().(*Snapshot)
		if s == nil {
			http.Error(w, "snapshot not ready", http.StatusServiceUnavailable)
			return
		}
		allowed := s.Allowed(sub, obj, act)
		n.checks.Add(1)
		writeJSON(w, http.StatusOK, authzResp{
			Allowed: allowed, Version: s.Version, Sub: sub, Obj: obj, Act: act,
			SnapshotAgeMS: s.Age().Milliseconds(),
			LatencyUS:     time.Since(start).Microseconds(),
		})
	})
	mux.HandleFunc("/status", func(w http.ResponseWriter, r *http.Request) {
		s, _ := n.snap.Load().(*Snapshot)
		resp := statusResp{
			Node: n.addr, SubscriptionOK: n.subAlive.Load(), Checks: n.checks.Load(),
			ReloadOK: n.reloadOK.Load(), ReloadFail: n.reloadFail.Load(),
			PollEveryMS: n.pollEvery.Milliseconds(), ReconcileMS: n.reconcileEvery.Milliseconds(),
		}
		if s != nil {
			resp.Version = s.Version
			resp.SnapshotAgeMS = s.Age().Milliseconds()
			resp.Digest = s.Digest
		}
		writeJSON(w, http.StatusOK, resp)
	})
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, "ok\n")
	})
	return mux
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(v)
}

func runPDP(args []string) error {
	fs := flag.NewFlagSet("pdp", flag.ExitOnError)
	addr := fs.String("addr", ":18091", "HTTP listen address")
	redisAddr := fs.String("redis", "127.0.0.1:6390", "Redis address")
	poll := fs.Duration("poll", 200*time.Millisecond, "version poll interval, 0 disables")
	reconcile := fs.Duration("reconcile", 3*time.Second, "unconditional full reconcile interval")
	fs.Parse(args)

	lg := log.New(os.Stdout, "", log.LstdFlags|log.Lmicroseconds)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	n := newNode(*addr, *redisAddr, *poll, *reconcile, lg)
	n.logf("event=start redis=%s poll=%s reconcile=%s", *redisAddr, *poll, *reconcile)
	if err := n.rdb.Ping(ctx).Err(); err != nil {
		return fmt.Errorf("redis ping %s: %w", *redisAddr, err)
	}
	n.reload(ctx, "startup")
	if n.snap.Load() == nil {
		return errors.New("startup snapshot load failed; refusing to serve without policy")
	}

	go n.subscribeLoop(ctx)
	go n.pollLoop(ctx)
	go n.reconcileLoop(ctx)

	srv := &http.Server{Addr: *addr, Handler: n.handler(), ReadHeaderTimeout: 2 * time.Second}
	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutdownCtx)
	}()
	n.logf("event=http_listen addr=%s", *addr)
	err := srv.ListenAndServe()
	if err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	n.logf("event=stopped")
	return nil
}

// ---------------------------------------------------------------- control plane

func runSeed(args []string) error {
	fs := flag.NewFlagSet("seed", flag.ExitOnError)
	redisAddr := fs.String("redis", "127.0.0.1:6390", "Redis address")
	file := fs.String("file", "policy-seed.json", "seed policy image (control-plane data, not compiled into the PDP)")
	fs.Parse(args)

	ctx := context.Background()
	rdb := newRedis(*redisAddr)
	defer rdb.Close()
	p, err := loadPolicyFile(*file)
	if err != nil {
		return err
	}
	rows, err := marshalPolicy(p)
	if err != nil {
		return err
	}
	if err := rdb.MSet(ctx, versionKey, "1", rowsKey, rows).Err(); err != nil {
		return err
	}
	if err := publishVersion(ctx, rdb, 1); err != nil {
		return err
	}
	fmt.Printf("seed redis=%s version=1 rows_bytes=%d\n", *redisAddr, len(rows))
	fmt.Println(rows)
	return nil
}

type stringList []string

func (s *stringList) String() string { return strings.Join(*s, ",") }
func (s *stringList) Set(v string) error {
	*s = append(*s, v)
	return nil
}

func runUpdate(args []string) error {
	fs := flag.NewFlagSet("update", flag.ExitOnError)
	redisAddr := fs.String("redis", "127.0.0.1:6390", "Redis address")
	var grants, revokes stringList
	fs.Var(&grants, "grant", "role:obj:act (repeatable)")
	fs.Var(&revokes, "revoke", "role:obj:act (repeatable)")
	badJSON := fs.Bool("bad-json", false, "write a truncated/invalid policy document (failure injection)")
	rebuild := fs.Bool("rebuild", false, "ignore current rows and rebuild from the seed policy image (disaster recovery)")
	rebuildFile := fs.String("rebuild-file", "policy-seed.json", "authoritative policy image used by -rebuild")
	fs.Parse(args)

	ctx := context.Background()
	rdb := newRedis(*redisAddr)
	defer rdb.Close()

	if *badJSON {
		// 真实故障形态：发布流水线把半截 JSON 写进了 policy:rows。
		rows := `{"grants": {"manager": ["order:read"`
		v, err := commitPolicy(ctx, rdb, rows)
		if err != nil {
			return err
		}
		if err := publishVersion(ctx, rdb, v); err != nil {
			return err
		}
		fmt.Printf("update version=%d action=bad_json rows=%q\n", v, rows)
		return nil
	}

	if len(grants) == 0 && len(revokes) == 0 && !*rebuild {
		return errors.New("update needs at least one -grant or -revoke (or -bad-json / -rebuild)")
	}
	mutate := func(p *Policy) error {
		for _, g := range grants {
			if err := grantPerm(p, g); err != nil {
				return err
			}
		}
		for _, r := range revokes {
			if err := revokePerm(p, r); err != nil {
				return err
			}
		}
		return nil
	}
	var v int64
	var rows string
	var err error
	if *rebuild {
		// 故障恢复：policy:rows 已经是坏数据，读不出来，只能从权威镜像重建。
		p, err := loadPolicyFile(*rebuildFile)
		if err != nil {
			return err
		}
		if err := mutate(p); err != nil {
			return err
		}
		rows, err = marshalPolicy(p)
		if err != nil {
			return err
		}
		v, err = commitPolicy(ctx, rdb, rows)
	} else {
		v, rows, err = applyMutation(ctx, rdb, mutate)
	}
	if err != nil {
		return err
	}
	if err := publishVersion(ctx, rdb, v); err != nil {
		return err
	}
	actions := append(append([]string{}, prefixAll("grant", grants)...), prefixAll("revoke", revokes)...)
	if *rebuild {
		actions = append([]string{"rebuild_from_default"}, actions...)
	}
	fmt.Printf("update version=%d action=%s publish_epoch_ms=%d\n", v, strings.Join(actions, ","), time.Now().UnixMilli())
	fmt.Println(rows)
	return nil
}

func prefixAll(prefix string, xs []string) []string {
	out := make([]string, len(xs))
	for i, x := range xs {
		out[i] = prefix + " " + x
	}
	return out
}

// ---------------------------------------------------------------- HTTP probing

type observation struct {
	At      time.Time
	Allowed bool
	Version int64
}

type recorder struct {
	mu  sync.Mutex
	obs []observation
}

func (r *recorder) add(o observation) {
	r.mu.Lock()
	r.obs = append(r.obs, o)
	r.mu.Unlock()
}

func (r *recorder) snapshot() []observation {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]observation, len(r.obs))
	copy(out, r.obs)
	return out
}

type prober struct {
	addr string
	rec  *recorder
}

func startProbers(ctx context.Context, addrs []string, sub, obj, act string, interval time.Duration) []*prober {
	client := &http.Client{Timeout: 2 * time.Second, Transport: &http.Transport{MaxIdleConnsPerHost: 64}}
	var out []*prober
	for _, addr := range addrs {
		p := &prober{addr: addr, rec: &recorder{}}
		out = append(out, p)
		go func(p *prober, addr string) {
			for {
				select {
				case <-ctx.Done():
					return
				default:
				}
				r, err := fetchAuthz(ctx, client, addr, sub, obj, act)
				if err == nil {
					p.rec.add(observation{At: time.Now(), Allowed: r.Allowed, Version: r.Version})
				}
				select {
				case <-ctx.Done():
					return
				case <-time.After(interval):
				}
			}
		}(p, addr)
	}
	return out
}

func fetchAuthz(ctx context.Context, c *http.Client, base, sub, obj, act string) (authzResp, error) {
	var out authzResp
	q := url.Values{}
	q.Set("sub", sub)
	q.Set("obj", obj)
	q.Set("act", act)
	u := strings.TrimRight(base, "/") + "/authz?" + q.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return out, err
	}
	resp, err := c.Do(req)
	if err != nil {
		return out, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return out, fmt.Errorf("http %d: %s", resp.StatusCode, strings.TrimSpace(string(b)))
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return out, err
	}
	return out, nil
}

func normalizeNodeAddr(s string) string {
	if !strings.Contains(s, "://") {
		if strings.HasPrefix(s, ":") {
			s = "http://127.0.0.1" + s
		} else if _, err := strconv.Atoi(s); err == nil {
			s = "http://127.0.0.1:" + s
		} else {
			s = "http://" + s
		}
	}
	return strings.TrimRight(s, "/")
}

func splitList(s string) []string {
	var out []string
	for _, x := range strings.Split(s, ",") {
		x = strings.TrimSpace(x)
		if x != "" {
			out = append(out, normalizeNodeAddr(x))
		}
	}
	return out
}

func firstMatch(obs []observation, since time.Time, version int64, want bool) (observation, bool) {
	for _, o := range obs {
		if o.At.Before(since) {
			continue
		}
		if o.Version == version && o.Allowed == want {
			return o, true
		}
	}
	return observation{}, false
}

func runMeasure(args []string) error {
	fs := flag.NewFlagSet("measure", flag.ExitOnError)
	nodes := fs.String("nodes", "18091,18092", "comma separated node addresses")
	grantSpec := fs.String("grant", "manager:invoice:read", "permission toggled every round")
	sub := fs.String("sub", "u-alice", "subject")
	obj := fs.String("obj", "invoice", "object")
	act := fs.String("act", "read", "action")
	rounds := fs.Int("rounds", 3, "publish rounds")
	timeout := fs.Duration("timeout", 5*time.Second, "per-round timeout")
	redisAddr := fs.String("redis", "127.0.0.1:6390", "Redis address")
	fs.Parse(args)

	addrs := splitList(*nodes)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	rdb := newRedis(*redisAddr)
	defer rdb.Close()

	fmt.Printf("measure nodes=%s sub=%s obj=%s act=%s rounds=%d\n", strings.Join(addrs, ","), *sub, *obj, *act, *rounds)
	fmt.Printf("%-5s %-7s %-6s %-46s %s\n", "round", "version", "expect", "change", "publish->effective (ms)")
	for i := 0; i < *rounds; i++ {
		makeAllowed := i%2 == 0
		change := "grant " + *grantSpec
		if !makeAllowed {
			change = "revoke " + *grantSpec
		}
		roundCtx, roundCancel := context.WithCancel(ctx)
		probers := startProbers(roundCtx, addrs, *sub, *obj, *act, time.Millisecond)
		time.Sleep(30 * time.Millisecond)

		v, _, err := applyMutation(context.Background(), rdb, func(p *Policy) error {
			if makeAllowed {
				return grantPerm(p, *grantSpec)
			}
			return revokePerm(p, *grantSpec)
		})
		if err != nil {
			roundCancel()
			return err
		}
		t0 := time.Now()
		if err := publishVersion(context.Background(), rdb, v); err != nil {
			roundCancel()
			return err
		}

		var ms []string
		ok := true
		deadline := time.Now().Add(*timeout)
		for _, p := range probers {
			var hit observation
			found := false
			for time.Now().Before(deadline) {
				if h, yes := firstMatch(p.rec.snapshot(), t0, v, makeAllowed); yes {
					hit, found = h, true
					break
				}
				time.Sleep(time.Millisecond)
			}
			if !found {
				ok = false
				ms = append(ms, fmt.Sprintf("%s=TIMEOUT", p.addr))
				continue
			}
			d := hit.At.Sub(t0)
			if d < 0 {
				d = 0
			}
			ms = append(ms, fmt.Sprintf("%s=%.3f", p.addr, float64(d.Microseconds())/1000))
		}
		roundCancel()
		fmt.Printf("%-5d %-7d %-6v %-46s %s\n", i+1, v, makeAllowed, change, strings.Join(ms, "  "))
		if !ok {
			return fmt.Errorf("round %d did not converge within %s", i+1, *timeout)
		}
		fmt.Printf("      first_response=%s\n", firstResponseLine(probers[0], t0, v, makeAllowed))
	}
	return nil
}

func firstResponseLine(p *prober, since time.Time, version int64, want bool) string {
	if h, ok := firstMatch(p.rec.snapshot(), since, version, want); ok {
		return fmt.Sprintf("node=%s at_ms=%.3f allowed=%v version=%d", p.addr, float64(h.At.Sub(since).Microseconds())/1000, h.Allowed, h.Version)
	}
	return "node=" + p.addr + " no response"
}

func runStale(args []string) error {
	fs := flag.NewFlagSet("stale", flag.ExitOnError)
	nodes := fs.String("nodes", "18091", "comma separated node addresses")
	var grants, revokes stringList
	fs.Var(&grants, "grant", "role:obj:act (repeatable)")
	fs.Var(&revokes, "revoke", "role:obj:act (repeatable)")
	sub := fs.String("sub", "u-alice", "subject")
	obj := fs.String("obj", "invoice", "object")
	act := fs.String("act", "read", "action")
	expect := fs.Bool("expect", true, "expected decision after publish")
	interval := fs.Duration("interval", 5*time.Millisecond, "probe interval")
	duration := fs.Duration("duration", 8*time.Second, "max observation window")
	redisAddr := fs.String("redis", "127.0.0.1:6390", "Redis address")
	fs.Parse(args)

	addrs := splitList(*nodes)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	rdb := newRedis(*redisAddr)
	defer rdb.Close()

	probers := startProbers(ctx, addrs, *sub, *obj, *act, *interval)
	time.Sleep(100 * time.Millisecond)

	v, _, err := applyMutation(context.Background(), rdb, func(p *Policy) error {
		for _, g := range grants {
			if err := grantPerm(p, g); err != nil {
				return err
			}
		}
		for _, r := range revokes {
			if err := revokePerm(p, r); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	t0 := time.Now()
	if err := publishVersion(context.Background(), rdb, v); err != nil {
		return err
	}
	fmt.Printf("stale published_version=%d sub=%s obj=%s act=%s expect=%v publish_epoch_ms=%d\n", v, *sub, *obj, *act, *expect, t0.UnixMilli())

	deadline := t0.Add(*duration)
	hits := make(map[string]observation)
	for time.Now().Before(deadline) {
		all := true
		for _, p := range probers {
			if _, done := hits[p.addr]; done {
				continue
			}
			if h, ok := firstMatch(p.rec.snapshot(), t0, v, *expect); ok {
				hits[p.addr] = h
			} else {
				all = false
			}
		}
		if all {
			break
		}
		time.Sleep(time.Millisecond)
	}
	time.Sleep(100 * time.Millisecond)
	cancel()

	for _, p := range probers {
		h, ok := hits[p.addr]
		obs := p.rec.snapshot()
		var after, wrong int
		var lastWrong observation
		for _, o := range obs {
			if o.At.Before(t0) {
				continue
			}
			if ok && !o.At.Before(h.At) {
				break
			}
			after++
			if o.Allowed != *expect {
				wrong++
				lastWrong = o
			}
		}
		if !ok {
			fmt.Printf("node=%s CONVERGE_TIMEOUT within=%s wrong_decisions=%d requests_after_publish=%d\n", p.addr, *duration, wrong, after)
			continue
		}
		d := h.At.Sub(t0)
		if d < 0 {
			d = 0
		}
		fmt.Printf("node=%s stale_window_ms=%.3f first_correct_version=%d wrong_decisions=%d requests_after_publish=%d last_wrong_version=%d last_wrong_allowed=%v\n",
			p.addr, float64(d.Microseconds())/1000, h.Version, wrong, after, lastWrong.Version, lastWrong.Allowed)
	}
	return nil
}

func msSince(t time.Time) float64 { return float64(time.Since(t).Microseconds()) / 1000 }

// ---------------------------------------------------------------- main

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: permctl <seed|update|pdp|measure|stale|check> [flags]")
		os.Exit(2)
	}
	var err error
	switch os.Args[1] {
	case "seed":
		err = runSeed(os.Args[2:])
	case "update":
		err = runUpdate(os.Args[2:])
	case "pdp":
		err = runPDP(os.Args[2:])
	case "measure":
		err = runMeasure(os.Args[2:])
	case "stale":
		err = runStale(os.Args[2:])
	case "check":
		err = runCheck(os.Args[2:])
	default:
		err = fmt.Errorf("unknown command %q", os.Args[1])
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func runCheck(args []string) error {
	fs := flag.NewFlagSet("check", flag.ExitOnError)
	addr := fs.String("addr", "18091", "node address")
	sub := fs.String("sub", "u-alice", "subject")
	obj := fs.String("obj", "invoice", "object")
	act := fs.String("act", "read", "action")
	fs.Parse(args)
	base := normalizeNodeAddr(*addr)
	start := time.Now()
	c := &http.Client{Timeout: 2 * time.Second}
	r, err := fetchAuthz(context.Background(), c, base, *sub, *obj, *act)
	if err != nil {
		return err
	}
	fmt.Printf("GET %s/authz?sub=%s&obj=%s&act=%s -> allowed=%v version=%d snapshot_age_ms=%d wall_ms=%.3f\n",
		base, *sub, *obj, *act, r.Allowed, r.Version, r.SnapshotAgeMS, msSince(start))
	return nil
}
