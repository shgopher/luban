// 49.3 权限中心 · 身份源同步器（Keycloak → 策略库）
//
// 只做一件事：把 Keycloak 的“组 → 成员”翻译成策略库的 user_role 行，
// 并让“成员被移出组”真的变成一次授权回收 + 一条审计。
//
// 设计上的几个刻意选择：
//   - 只读写 granted_by='keycloak:perm-sync' 的行，手工授权不碰；
//   - 组名到角色 id 不做隐式猜测，role 表里没有同名角色就跳过并打印；
//   - 不用 webhook：每次全量拉取 + 对账，幂等，丢一次事件不会永久陈旧；
//   - SQLite 走本机 sqlite3 CLI（标准库 os/exec），避免给示例引入 cgo 驱动。
package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"sort"
	"strings"
	"time"
)

const managedBy = "keycloak:perm-sync"

// ---------- 策略库（49.3 schema 的子集，字段与原表一致） ----------

const schemaSQL = `
PRAGMA foreign_keys = ON;

CREATE TABLE IF NOT EXISTS account (
  uid       TEXT NOT NULL PRIMARY KEY,
  nickname  TEXT NOT NULL,
  dept_id   TEXT NOT NULL,
  tenant_id TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS role (
  id      TEXT NOT NULL PRIMARY KEY,
  name    TEXT NOT NULL,
  parent  TEXT REFERENCES role(id),
  builtin INTEGER NOT NULL DEFAULT 0 CHECK (builtin IN (0, 1))
);

CREATE TABLE IF NOT EXISTS permission (
  code       TEXT NOT NULL PRIMARY KEY,
  res_type   TEXT NOT NULL,
  action     TEXT NOT NULL,
  risk_level INTEGER NOT NULL DEFAULT 1 CHECK (risk_level BETWEEN 1 AND 3)
);

CREATE TABLE IF NOT EXISTS role_permission (
  role_id TEXT NOT NULL REFERENCES role(id),
  code    TEXT NOT NULL REFERENCES permission(code),
  scope   TEXT NOT NULL CHECK (scope IN ('self', 'dept', 'dept_sub', 'tenant', 'global')),
  PRIMARY KEY (role_id, code)
);

CREATE TABLE IF NOT EXISTS user_role (
  uid        TEXT NOT NULL REFERENCES account(uid),
  role_id    TEXT NOT NULL REFERENCES role(id),
  tenant_id  TEXT NOT NULL,
  granted_by TEXT NOT NULL,
  granted_at TEXT NOT NULL,
  expire_at  TEXT,
  PRIMARY KEY (uid, role_id, tenant_id)
);

CREATE TABLE IF NOT EXISTS permission_audit (
  id      INTEGER PRIMARY KEY AUTOINCREMENT,
  actor   TEXT NOT NULL,
  subject TEXT NOT NULL,
  code    TEXT NOT NULL,
  scope   TEXT NOT NULL,
  action  TEXT NOT NULL CHECK (action IN ('grant', 'revoke')),
  ts      TEXT NOT NULL,
  note    TEXT
);
`

// 种子：两个角色、三条权限、两个账号。group 名与 role.id 同名是这套同步的约定。
const seedSQL = `
INSERT OR IGNORE INTO role (id, name, parent, builtin) VALUES
  ('manager', '部门经理', NULL, 1),
  ('finance', '财务', NULL, 1),
  ('employee', '普通员工', NULL, 1);

INSERT OR IGNORE INTO permission (code, res_type, action, risk_level) VALUES
  ('order:read',   'order',   'read',   1),
  ('order:refund', 'order',   'refund', 3),
  ('invoice:read', 'invoice', 'read',   2);

INSERT OR IGNORE INTO role_permission (role_id, code, scope) VALUES
  ('manager',  'order:read',   'dept_sub'),
  ('manager',  'order:refund', 'dept'),
  ('finance',  'invoice:read', 'tenant'),
  ('finance',  'order:read',   'tenant'),
  ('employee', 'order:read',   'self');

INSERT OR IGNORE INTO account (uid, nickname, dept_id, tenant_id) VALUES
  ('alice', 'Alice', 'd-east', 't-001'),
  ('bob',   'Bob',   'd-east', 't-001');
`

type DB struct{ path string }

func (d *DB) exec(sqlText string) error {
	cmd := exec.Command("sqlite3", "-bail", d.path)
	cmd.Stdin = strings.NewReader(sqlText)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("sqlite3 执行失败: %v: %s", err, strings.TrimSpace(stderr.String()))
	}
	return nil
}

// query 用 sqlite3 -json 把结果读成 JSON，再解到 out。
func (d *DB) query(sqlText string, out any) error {
	cmd := exec.Command("sqlite3", "-json", "-bail", d.path, sqlText)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	b, err := cmd.Output()
	if err != nil {
		return fmt.Errorf("sqlite3 查询失败: %v: %s", err, strings.TrimSpace(stderr.String()))
	}
	if len(bytes.TrimSpace(b)) == 0 {
		return nil // 空结果集时 -json 不输出 "[]"
	}
	if err := json.Unmarshal(b, out); err != nil {
		return fmt.Errorf("解析 sqlite3 JSON 失败: %v（原始输出 %q）", err, string(b))
	}
	return nil
}

func q(s string) string { return "'" + strings.ReplaceAll(s, "'", "''") + "'" }

// ---------- Keycloak REST ----------

type kcGroup struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}
type kcUser struct {
	ID       string `json:"id"`
	Username string `json:"username"`
}

type client struct {
	http *http.Client
	base string
}

func (c *client) getJSON(path, token string, out any) (int, time.Duration, error) {
	req, err := http.NewRequest(http.MethodGet, c.base+path, nil)
	if err != nil {
		return 0, 0, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	start := time.Now()
	resp, err := c.http.Do(req)
	elapsed := time.Since(start)
	if err != nil {
		return 0, elapsed, err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if resp.StatusCode >= 300 {
		return resp.StatusCode, elapsed, fmt.Errorf("http=%d body=%s", resp.StatusCode, truncate(string(body), 300))
	}
	if out != nil {
		if err := json.Unmarshal(body, out); err != nil {
			return resp.StatusCode, elapsed, fmt.Errorf("解析 %s 响应失败: %v", path, err)
		}
	}
	return resp.StatusCode, elapsed, nil
}

func (c *client) token(realm, clientID, secret string) (string, int, int, time.Duration, error) {
	form := url.Values{
		"grant_type":    {"client_credentials"},
		"client_id":     {clientID},
		"client_secret": {secret},
	}
	start := time.Now()
	resp, err := c.http.PostForm(c.base+"/realms/"+realm+"/protocol/openid-connect/token", form)
	elapsed := time.Since(start)
	if err != nil {
		return "", 0, 0, elapsed, err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode != http.StatusOK {
		return "", 0, resp.StatusCode, elapsed, fmt.Errorf("token http=%d body=%s", resp.StatusCode, truncate(string(body), 300))
	}
	var tr struct {
		AccessToken string `json:"access_token"`
		ExpiresIn   int    `json:"expires_in"`
	}
	if err := json.Unmarshal(body, &tr); err != nil {
		return "", 0, resp.StatusCode, elapsed, err
	}
	return tr.AccessToken, tr.ExpiresIn, resp.StatusCode, elapsed, nil
}

// ---------- 同步 ----------

type grant struct {
	UID       string `json:"uid"`
	RoleID    string `json:"role_id"`
	GrantedAt string `json:"granted_at"`
	GrantedBy string `json:"granted_by"`
}

type auditRow struct {
	ID      int    `json:"id"`
	Action  string `json:"action"`
	Subject string `json:"subject"`
	Code    string `json:"code"`
	Note    string `json:"note"`
	TS      string `json:"ts"`
}

type pair struct{ UID, Role string }

func (p pair) key() string { return p.UID + "\x00" + p.Role }
func (p pair) String() string {
	return fmt.Sprintf("%s -> %s", p.UID, p.Role)
}

func main() {
	base := flag.String("kc", env("KEYCLOAK_URL", "http://127.0.0.1:18088"), "Keycloak base URL")
	realm := flag.String("realm", env("REALM", "luban49"), "realm 名")
	clientID := flag.String("client-id", env("CLIENT", "perm-sync"), "service account client id")
	secret := flag.String("client-secret", env("CLIENT_SECRET", "perm-sync-secret-49.3"), "client secret")
	dbPath := flag.String("db", "permcenter.db", "SQLite 策略库路径")
	tenant := flag.String("tenant", env("TENANT", "t-001"), "本示例只同步一个租户")
	decideOnly := flag.Bool("decide-only", false, "不连 Keycloak，只按库里的 user_role 打印判定")
	probeUID := flag.String("probe-uid", "alice", "判定主体")
	probeCode := flag.String("probe-code", "order:refund", "判定权限码")
	probeDept := flag.String("probe-dept", "d-east", "资源所属部门")
	probeTenant := flag.String("probe-tenant", "t-001", "资源所属租户")
	flag.Parse()

	if _, err := exec.LookPath("sqlite3"); err != nil {
		fatal("找不到 sqlite3（macOS 自带 3.43.2；Linux 装 sqlite3 包）")
	}
	if *decideOnly {
		if _, err := os.Stat(*dbPath); err != nil {
			fatal("策略库不存在，先跑一次同步：" + *dbPath)
		}
	}

	db := &DB{path: *dbPath}
	if err := db.exec(schemaSQL + seedSQL); err != nil {
		fatal(err.Error())
	}

	if *decideOnly {
		decide(db, *probeUID, *probeCode, *probeDept, *probeTenant, *tenant)
		return
	}

	kc := &client{http: &http.Client{Timeout: 20 * time.Second}, base: strings.TrimRight(*base, "/")}
	fmt.Printf("[%s] 同步开始：realm=%s client=%s db=%s tenant=%s\n",
		now(), *realm, *clientID, *dbPath, *tenant)

	token, expiresIn, code, elapsed, err := kc.token(*realm, *clientID, *secret)
	fmt.Printf("[%s] POST /realms/%s/protocol/openid-connect/token  client_credentials  http=%d %.1fms  expires_in=%ds  token=%d 字节\n",
		now(), *realm, code, float64(elapsed.Microseconds())/1000, expiresIn, len(token))
	if err != nil {
		fatal("拿 admin token 失败：" + err.Error())
	}

	var groups []kcGroup
	code, elapsed, err = kc.getJSON("/admin/realms/"+*realm+"/groups?briefRepresentation=true&max=1000", token, &groups)
	fmt.Printf("[%s] GET  /admin/realms/%s/groups  http=%d %.1fms  groups=%d\n",
		now(), *realm, code, float64(elapsed.Microseconds())/1000, len(groups))
	if err != nil {
		fatal("拉组失败：" + err.Error())
	}

	// 角色表是“组名 → role_id”的唯一映射来源
	var roles []struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	}
	if err := db.query("SELECT id, name FROM role", &roles); err != nil {
		fatal(err.Error())
	}
	roleKnown := map[string]bool{}
	for _, r := range roles {
		roleKnown[r.ID] = true
	}

	var accounts []struct {
		UID string `json:"uid"`
	}
	if err := db.query("SELECT uid FROM account", &accounts); err != nil {
		fatal(err.Error())
	}
	knownUID := map[string]bool{}
	for _, a := range accounts {
		knownUID[a.UID] = true
	}

	desired := map[string]pair{}
	groupOf := map[string]string{}
	var skippedGroups, skippedUsers []string
	for _, g := range groups {
		if !roleKnown[g.Name] {
			skippedGroups = append(skippedGroups, g.Name)
			continue
		}
		var members []kcUser
		code, elapsed, err = kc.getJSON("/admin/realms/"+*realm+"/groups/"+g.ID+"/members?briefRepresentation=true&max=1000", token, &members)
		fmt.Printf("[%s] GET  /admin/realms/%s/groups/%s/members  http=%d %.1fms  组=%s 成员=%d\n",
			now(), *realm, g.ID[:8], code, float64(elapsed.Microseconds())/1000, g.Name, len(members))
		if err != nil {
			fatal("拉组成员失败：" + err.Error())
		}
		names := make([]string, 0, len(members))
		for _, m := range members {
			names = append(names, m.Username)
			if !knownUID[m.Username] {
				skippedUsers = append(skippedUsers, m.Username+"@"+g.Name)
				continue
			}
			p := pair{UID: m.Username, Role: g.Name}
			desired[p.key()] = p
			groupOf[p.key()] = g.Name
		}
		sort.Strings(names)
		fmt.Printf("         成员：%s\n", strings.Join(names, ", "))
	}
	if len(skippedGroups) > 0 {
		fmt.Printf("         跳过组（role 表没有同名角色）：%s\n", strings.Join(skippedGroups, ", "))
	}
	if len(skippedUsers) > 0 {
		sort.Strings(skippedUsers)
		fmt.Printf("         跳过账号（策略库 account 表未登记）：%s\n", strings.Join(skippedUsers, ", "))
	}

	var current []grant
	if err := db.query(fmt.Sprintf(
		"SELECT uid, role_id, granted_by, granted_at FROM user_role WHERE tenant_id=%s ORDER BY uid, role_id", q(*tenant)), &current); err != nil {
		fatal(err.Error())
	}
	managed := map[string]grant{}
	for _, g := range current {
		if strings.HasPrefix(g.GrantedBy, "keycloak:") {
			managed[pair{g.UID, g.RoleID}.key()] = g
		}
	}

	var adds, removes []pair
	for k, p := range desired {
		if _, ok := managed[k]; !ok {
			adds = append(adds, p)
		}
	}
	for k, g := range managed {
		if _, ok := desired[k]; !ok {
			removes = append(removes, pair{g.UID, g.RoleID})
		}
	}
	sort.Slice(adds, func(i, j int) bool { return adds[i].key() < adds[j].key() })
	sort.Slice(removes, func(i, j int) bool { return removes[i].key() < removes[j].key() })

	fmt.Printf("\n同步前：user_role %d 条（其中 %s 管理 %d 条，手工授权 %d 条）\n",
		len(current), managedBy, len(managed), len(current)-len(managed))

	var maxAudit int
	var maxRows []struct {
		ID int `json:"id"`
	}
	if err := db.query("SELECT COALESCE(MAX(id),0) AS id FROM permission_audit", &maxRows); err != nil {
		fatal(err.Error())
	}
	if len(maxRows) > 0 {
		maxAudit = maxRows[0].ID
	}

	ts := now()
	var sqlBuf strings.Builder
	sqlBuf.WriteString("PRAGMA foreign_keys=ON;\nBEGIN;\n")
	manualKept := 0
	kept := map[string]bool{}
	for _, p := range adds {
		// 同一 (uid, role, tenant) 已有手工授权时保留手工行，不静默改来源
		var existing []grant
		if err := db.query(fmt.Sprintf(
			"SELECT uid, role_id, granted_by, granted_at FROM user_role WHERE uid=%s AND role_id=%s AND tenant_id=%s",
			q(p.UID), q(p.Role), q(*tenant)), &existing); err != nil {
			fatal(err.Error())
		}
		if len(existing) > 0 {
			manualKept++
			kept[p.key()] = true
			fmt.Printf("  = %s（已有 %s 授权，保留不覆盖）\n", p, existing[0].GrantedBy)
			continue
		}
		fmt.Fprintf(&sqlBuf, `INSERT INTO user_role (uid, role_id, tenant_id, granted_by, granted_at, expire_at)
  VALUES (%s, %s, %s, %s, %s, NULL);
`, q(p.UID), q(p.Role), q(*tenant), q(managedBy), q(ts))
		fmt.Fprintf(&sqlBuf, `INSERT INTO permission_audit (actor, subject, code, scope, action, ts, note)
  VALUES (%s, %s, %s, '-', 'grant', %s, %s);
`, q(managedBy), q(p.UID), q("role:"+p.Role), q(ts),
			q("source=keycloak realm="+*realm+" group="+groupOf[p.key()]+" via client_credentials client="+*clientID))
	}
	for _, p := range removes {
		fmt.Fprintf(&sqlBuf, "DELETE FROM user_role WHERE uid=%s AND role_id=%s AND tenant_id=%s AND granted_by=%s;\n",
			q(p.UID), q(p.Role), q(*tenant), q(managedBy))
		fmt.Fprintf(&sqlBuf, `INSERT INTO permission_audit (actor, subject, code, scope, action, ts, note)
  VALUES (%s, %s, %s, '-', 'revoke', %s, %s);
`, q(managedBy), q(p.UID), q("role:"+p.Role), q(ts),
			q("source=keycloak realm="+*realm+" group removed; group="+p.Role+" client="+*clientID))
	}
	sqlBuf.WriteString("COMMIT;\n")
	if len(adds) > 0 || len(removes) > 0 {
		if err := db.exec(sqlBuf.String()); err != nil {
			fatal(err.Error())
		}
	}

	added := 0
	for _, p := range adds {
		if !kept[p.key()] {
			added++
		}
	}
	if added == 0 {
		fmt.Println("新增授权 0 条")
	} else {
		fmt.Printf("新增授权 %d 条：\n", added)
		for _, p := range adds {
			if kept[p.key()] {
				continue
			}
			fmt.Printf("  + %s（granted_by=%s, granted_at=%s）\n", p, managedBy, ts)
		}
	}
	if len(removes) == 0 {
		fmt.Println("回收授权 0 条")
	} else {
		fmt.Printf("回收授权 %d 条：\n", len(removes))
		for _, p := range removes {
			fmt.Printf("  - %s（删除 user_role 行并写 permission_audit action=revoke）\n", p)
		}
	}
	if manualKept > 0 {
		fmt.Printf("手工授权保留 %d 条（同步只动 %s 来源）\n", manualKept, managedBy)
	}

	var after []grant
	if err := db.query(fmt.Sprintf(
		"SELECT uid, role_id, granted_by, granted_at FROM user_role WHERE tenant_id=%s ORDER BY uid, role_id", q(*tenant)), &after); err != nil {
		fatal(err.Error())
	}
	var managedAfter int
	for _, g := range after {
		if strings.HasPrefix(g.GrantedBy, "keycloak:") {
			managedAfter++
		}
	}
	fmt.Printf("同步后：user_role %d 条（其中 %s 管理 %d 条）\n", len(after), managedBy, managedAfter)

	var newAudits []auditRow
	if err := db.query(fmt.Sprintf(
		"SELECT id, action, subject, code, note, ts FROM permission_audit WHERE id > %d ORDER BY id", maxAudit), &newAudits); err != nil {
		fatal(err.Error())
	}
	if len(newAudits) > 0 {
		fmt.Printf("本次写入 permission_audit %d 条：\n", len(newAudits))
		for _, a := range newAudits {
			fmt.Printf("  #%d %-6s subject=%-6s code=%-16s note=%s\n", a.ID, a.Action, a.Subject, a.Code, a.Note)
		}
	}

	fmt.Println()
	decide(db, *probeUID, *probeCode, *probeDept, *probeTenant, *tenant)
}

// decide 是“策略库视角”的判定：只查 user_role ⋈ role_permission ⋈ account，
// 不依赖 Keycloak 是否在线——身份源同步与在线判定是两条路径。
func decide(db *DB, uid, code, resDept, resTenant, tenant string) {
	var roles []struct {
		RoleID    string `json:"role_id"`
		GrantedBy string `json:"granted_by"`
		GrantedAt string `json:"granted_at"`
	}
	if err := db.query(fmt.Sprintf(
		"SELECT role_id, granted_by, granted_at FROM user_role WHERE uid=%s AND tenant_id=%s ORDER BY role_id",
		q(uid), q(tenant)), &roles); err != nil {
		fatal(err.Error())
	}
	held := make([]string, 0, len(roles))
	for _, r := range roles {
		held = append(held, r.RoleID)
	}
	fmt.Printf("判定：%s 当前角色 [%s]（来源：%s）\n", uid, strings.Join(held, ", "), tenant)

	type hit struct {
		RoleID string `json:"role_id"`
		Scope  string `json:"scope"`
	}
	var hits []hit
	if err := db.query(fmt.Sprintf(`
SELECT ur.role_id AS role_id, rp.scope AS scope
FROM user_role ur
JOIN role_permission rp ON rp.role_id = ur.role_id
JOIN permission p ON p.code = rp.code
JOIN account a ON a.uid = ur.uid
WHERE ur.uid = %s AND ur.tenant_id = %s
  AND p.code = %s
  AND a.tenant_id = %s
  AND (
        (rp.scope IN ('dept', 'dept_sub') AND a.dept_id = %s)
     OR rp.scope IN ('tenant', 'global')
  )
ORDER BY ur.role_id`, q(uid), q(tenant), q(code), q(resTenant), q(resDept)), &hits); err != nil {
		fatal(err.Error())
	}

	allow := len(hits) > 0
	fmt.Printf("判定结果：%v —— %s 能否对部门 %s 的资源执行 %s（租户 %s）\n",
		allow, uid, resDept, code, resTenant)
	if allow {
		for _, h := range hits {
			fmt.Printf("  命中：role=%s scope=%s\n", h.RoleID, h.Scope)
		}
		return
	}
	if len(roles) == 0 {
		fmt.Printf("  理由：user_role 中没有 %s 的任何授权行\n", uid)
	} else {
		fmt.Printf("  理由：现有角色 [%s] 都没有覆盖 %s（或部门/租户不匹配）\n",
			strings.Join(held, ", "), code)
	}
}

// ---------- 小工具 ----------

func env(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func now() string { return time.Now().Format("2006-01-02T15:04:05-07:00") }

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "..."
}

func fatal(msg string) {
	fmt.Fprintln(os.Stderr, "错误："+msg)
	os.Exit(1)
}
