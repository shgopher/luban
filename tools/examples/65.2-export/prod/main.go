// 65.2 生产版：PostgreSQL 16 + Vault Transit（KMS）+ AES-256-GCM envelope encryption。
// 子命令：init / status / read / read-backup / export / shred-plan / shred-request /
//
//	delete-execute / shred-cancel / shred-finalize / route / cross-read / audit
package main

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/csv"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	_ "github.com/lib/pq"
)

var (
	pgDSN      = env("PG_DSN", "postgres://postgres:luban652@luban652-pg:5432/saas?sslmode=disable")
	vaultAddr  = env("VAULT_ADDR", "http://luban652-vault:8200")
	vaultToken = env("VAULT_TOKEN", "root")
	actor      = env("ACTOR", "ops-a")
)

func env(k, d string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return d
}

func must(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, "ERR:", err)
		os.Exit(1)
	}
}

func openDB() *sql.DB {
	db, err := sql.Open("postgres", pgDSN)
	must(err)
	db.SetMaxOpenConns(4)
	must(db.Ping())
	return db
}

// ---------- Vault Transit（KMS）----------

var httpClient = &http.Client{Timeout: 8 * time.Second}

func vaultDo(method, path string, body any) (int, []byte, error) {
	var r io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		r = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, vaultAddr+path, r)
	if err != nil {
		return 0, nil, err
	}
	req.Header.Set("X-Vault-Token", vaultToken)
	resp, err := httpClient.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer resp.Body.Close()
	out, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, out, nil
}

func vaultPath(tenant string) string { return "/v1/transit/keys/tenant-dek-" + tenant }

func ensureTransit() error {
	code, body, err := vaultDo("GET", "/v1/sys/mounts", nil)
	if err != nil {
		return err
	}
	if code == 200 && strings.Contains(string(body), `"transit/"`) {
		return nil
	}
	code, body, err = vaultDo("POST", "/v1/sys/mounts/transit", map[string]any{"type": "transit"})
	if err != nil {
		return err
	}
	if code >= 400 && !strings.Contains(string(body), "path is already in use") {
		return fmt.Errorf("vault enable transit: HTTP %d %s", code, strings.TrimSpace(string(body)))
	}
	return nil
}

func vaultCreateKey(tenant string) error {
	vaultDo("POST", vaultPath(tenant)+"/config", map[string]any{"deletion_allowed": true})
	vaultDo("DELETE", vaultPath(tenant), nil) // 重跑 init 时先清掉旧 key
	code, body, err := vaultDo("POST", "/v1/transit/keys/tenant-dek-"+tenant, map[string]any{"type": "aes256-gcm96"})
	if err != nil {
		return err
	}
	if code >= 400 {
		return fmt.Errorf("vault create key %s: HTTP %d %s", tenant, code, strings.TrimSpace(string(body)))
	}
	return nil
}

func vaultEncrypt(tenant string, dek []byte) (string, error) {
	code, body, err := vaultDo("POST", "/v1/transit/encrypt/tenant-dek-"+tenant,
		map[string]any{"plaintext": base64.StdEncoding.EncodeToString(dek)})
	if err != nil {
		return "", err
	}
	if code >= 400 {
		return "", fmt.Errorf("vault encrypt: HTTP %d %s", code, strings.TrimSpace(string(body)))
	}
	var out struct {
		Data struct{ Ciphertext string } `json:"data"`
	}
	if err := json.Unmarshal(body, &out); err != nil {
		return "", err
	}
	return out.Data.Ciphertext, nil
}

func vaultDecrypt(tenant, ct string) ([]byte, error) {
	code, body, err := vaultDo("POST", "/v1/transit/decrypt/tenant-dek-"+tenant, map[string]any{"ciphertext": ct})
	if err != nil {
		return nil, err
	}
	if code >= 400 {
		return nil, fmt.Errorf("vault decrypt: HTTP %d %s", code, strings.TrimSpace(string(body)))
	}
	var out struct {
		Data struct{ Plaintext string } `json:"data"`
	}
	if err := json.Unmarshal(body, &out); err != nil {
		return nil, err
	}
	return base64.StdEncoding.DecodeString(out.Data.Plaintext)
}

// ---------- AES-256-GCM 小工具 ----------

func aad(tenant string) []byte { return []byte(tenant + "|records.email") }

func seal(g cipher.AEAD, plain, aad []byte) []byte {
	nonce := make([]byte, g.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		panic(err)
	}
	return g.Seal(nonce, nonce, plain, aad) // nonce(12) || 密文 || tag(16)
}

func open(g cipher.AEAD, blob, aad []byte) ([]byte, error) {
	n := g.NonceSize()
	if len(blob) < n+16 {
		return nil, errors.New("密文太短")
	}
	return g.Open(nil, blob[:n], blob[n:], aad)
}

func newGCM(key []byte) (cipher.AEAD, error) {
	b, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(b)
}

func maskEmail(s string) string {
	at := strings.LastIndex(s, "@")
	if at <= 0 {
		return "***"
	}
	return s[:1] + "***" + s[at:]
}

// ---------- 审计 ----------

func audit(db *sql.DB, tenant, action, target, ticket, result, detail string) {
	_, err := db.Exec(`INSERT INTO audit_log(actor, tenant_id, action, target, ticket_no, result, detail)
		VALUES($1,$2,$3,$4,$5,$6,$7::jsonb)`, actor, tenant, action, target, ticket, result, detail)
	if err != nil {
		fmt.Fprintln(os.Stderr, "WARN audit:", err)
	}
}

// ---------- init ----------

const schema = `
DROP TABLE IF EXISTS audit_log, delete_task, tenant_region, warehouse_dim_user, records_index, records_backup, dek_meta, records, data_asset, tenant CASCADE;
CREATE TABLE tenant (tenant_id text PRIMARY KEY, name text NOT NULL, status text NOT NULL DEFAULT 'active');
CREATE TABLE tenant_region (tenant_id text PRIMARY KEY REFERENCES tenant, region text NOT NULL, residency_class text NOT NULL);
CREATE TABLE data_asset (
  asset_id text PRIMARY KEY, name text NOT NULL, store text NOT NULL, tenant_key text NOT NULL,
  contains_pii boolean NOT NULL, encrypted boolean NOT NULL, retention_days int,
  export_rule text NOT NULL, delete_rule text NOT NULL, owner text NOT NULL);
CREATE TABLE dek_meta (tenant_id text PRIMARY KEY REFERENCES tenant, wrapped_dek text, fingerprint text NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(), shredded_at timestamptz);
CREATE TABLE records (tenant_id text NOT NULL, id bigint NOT NULL, email bytea NOT NULL, amount int NOT NULL,
  payload text NOT NULL, created_at timestamptz NOT NULL DEFAULT now(), PRIMARY KEY (tenant_id, id));
CREATE TABLE records_backup (LIKE records INCLUDING ALL);
CREATE TABLE records_index (tenant_id text NOT NULL, id bigint NOT NULL, email_hash text NOT NULL, PRIMARY KEY (tenant_id, id));
CREATE TABLE warehouse_dim_user (tenant_id text NOT NULL, id bigint NOT NULL, amount int NOT NULL, PRIMARY KEY (tenant_id, id));
CREATE TABLE delete_task (task_id text PRIMARY KEY, tenant_id text NOT NULL, status text NOT NULL,
  requested_by text NOT NULL, approved_by text NOT NULL, ticket_no text NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(), scheduled_at timestamptz NOT NULL, finished_at timestamptz,
  detail jsonb NOT NULL DEFAULT '{}'::jsonb);
CREATE TABLE audit_log (id bigserial PRIMARY KEY, ts timestamptz NOT NULL DEFAULT now(), actor text NOT NULL,
  tenant_id text NOT NULL, action text NOT NULL, target text NOT NULL, ticket_no text NOT NULL DEFAULT '',
  result text NOT NULL, detail jsonb NOT NULL DEFAULT '{}'::jsonb);
`

func cmdInit() {
	db := openDB()
	defer db.Close()
	_, err := db.Exec(schema)
	must(err)
	must(ensureTransit())

	tenants := []struct {
		id, name, region, class string
		rows                    int
	}{
		{"t-001", "Alpha 公司", "cn-north-1", "domestic", 12347},
		{"t-002", "Beta GmbH", "eu-central-1", "gdpr", 1284},
		{"t-003", "Gamma 公司", "cn-north-1", "domestic", 4002},
	}
	assets := [][]any{
		{"records", "订单主表", "postgresql-16", "tenant_id", true, true, 30, "mask", "hard", "orders"},
		{"records_index", "搜索索引", "postgresql-records_index", "tenant_id", true, false, 30, "exclude", "hard", "search"},
		{"warehouse_dim_user", "数仓宽表", "postgresql-warehouse", "tenant_id", true, false, 30, "exclude", "hard", "data"},
		{"records_backup", "全量备份", "postgresql-records_backup", "tenant_id", true, true, 35, "include", "crypto_shred", "sre"},
		{"audit_log", "审计日志", "postgresql-audit", "tenant_id", false, false, 180, "include", "retain", "sec"},
	}
	for _, a := range assets {
		_, err := db.Exec(`INSERT INTO data_asset VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`, a...)
		must(err)
	}

	for _, t := range tenants {
		_, err := db.Exec(`INSERT INTO tenant(tenant_id,name) VALUES($1,$2)`, t.id, t.name)
		must(err)
		_, err = db.Exec(`INSERT INTO tenant_region VALUES($1,$2,$3)`, t.id, t.region, t.class)
		must(err)
		dek := make([]byte, 32)
		_, err = rand.Read(dek)
		must(err)
		must(vaultCreateKey(t.id))
		wrapped, err := vaultEncrypt(t.id, dek)
		must(err)
		sum := sha256.Sum256(dek)
		_, err = db.Exec(`INSERT INTO dek_meta(tenant_id, wrapped_dek, fingerprint) VALUES($1,$2,$3)`,
			t.id, wrapped, hex.EncodeToString(sum[:8]))
		must(err)

		g, err := newGCM(dek)
		must(err)
		tx, err := db.Begin()
		must(err)
		stmt, err := tx.Prepare(`COPY records(tenant_id,id,email,amount,payload) FROM STDIN`)
		must(err)
		for id := 1; id <= t.rows; id++ {
			mail := fmt.Sprintf("user-%05d@%s.example", id, t.id)
			ct := seal(g, []byte(mail), aad(t.id))
			_, err = stmt.Exec(t.id, id, ct, (id%9+1)*100, fmt.Sprintf("payload-%s-%08d", t.id, id))
			must(err)
		}
		must(stmt.Close())
		must(tx.Commit())

		fmt.Printf("init tenant=%s rows=%d vault_wrapped_len=%d dek_fp=%s\n",
			t.id, t.rows, len(wrapped), hex.EncodeToString(sum[:8]))
	}
	// 派生存储与下游副本（模拟 ES / 数仓 / 备份）
	_, err = db.Exec(`INSERT INTO records_backup SELECT * FROM records`)
	must(err)
	_, err = db.Exec(`INSERT INTO records_index
		SELECT tenant_id, id, encode(sha256(convert_to(tenant_id||':'||id, 'UTF8')), 'hex') FROM records`)
	must(err)
	_, err = db.Exec(`INSERT INTO warehouse_dim_user SELECT tenant_id, id, amount FROM records`)
	must(err)
	// 预先放入一条"无 region 映射"的租户记录用于 fail-closed 演示
	_, err = db.Exec(`INSERT INTO tenant(tenant_id,name) VALUES('t-404','未开通租户')`)
	must(err)
	fmt.Println("init 完成：10 张表 + 3 个租户 + 派生/下游副本 + Vault Transit 密钥")
}

// ---------- status ----------

func cmdStatus() {
	db := openDB()
	defer db.Close()
	rows, err := db.Query(`SELECT t.tenant_id, t.status, COALESCE(d.fingerprint,'-'), COALESCE(length(d.wrapped_dek),0),
		d.shredded_at IS NOT NULL,
		(SELECT count(*) FROM records r WHERE r.tenant_id=t.tenant_id),
		(SELECT count(*) FROM records_index i WHERE i.tenant_id=t.tenant_id),
		(SELECT count(*) FROM warehouse_dim_user w WHERE w.tenant_id=t.tenant_id),
		(SELECT count(*) FROM records_backup b WHERE b.tenant_id=t.tenant_id)
		FROM tenant t LEFT JOIN dek_meta d USING(tenant_id) ORDER BY t.tenant_id`)
	must(err)
	defer rows.Close()
	fmt.Printf("%-7s %-14s %-10s %-8s %-8s %-8s %-8s %-8s %s\n",
		"租户", "状态", "DEK指纹", "包裹长度", "主库", "索引", "数仓", "备份", "密钥已销毁")
	for rows.Next() {
		var id, st, fp string
		var wlen, rec, idx, dw, bak int
		var shredded bool
		must(rows.Scan(&id, &st, &fp, &wlen, &shredded, &rec, &idx, &dw, &bak))
		fmt.Printf("%-7s %-14s %-10s %-8d %-8d %-8d %-8d %-8d %v\n", id, st, fp, wlen, rec, idx, dw, bak, shredded)
	}
}

// ---------- read ----------

func readRow(db *sql.DB, table, tenant string, id int64, action, ticket string, logAudit bool) {
	var status string
	err := db.QueryRow(`SELECT status FROM tenant WHERE tenant_id=$1`, tenant).Scan(&status)
	if err != nil {
		fmt.Printf("读 %s id=%d 失败：tenant 不存在（%v）\n", tenant, id, err)
		os.Exit(1)
	}
	if status == "pending_shred" {
		var task, sched string
		_ = db.QueryRow(`SELECT task_id, to_char(scheduled_at at time zone 'UTC','YYYY-MM-DD"T"HH24:MI:SS"Z"')
			FROM delete_task WHERE tenant_id=$1 AND status IN ('pending_shred','deleted_pending_key')
			ORDER BY created_at DESC LIMIT 1`, tenant).Scan(&task, &sched)
		msg := fmt.Sprintf("租户 %s 处于 pending_shred（任务 %s，计划 %s）：读写已冻结，可 cancel 或等 finalize", tenant, task, sched)
		if logAudit {
			audit(db, tenant, action, table, ticket, "denied", `{"reason":"pending_shred"}`)
		}
		fmt.Printf("读 %s id=%d → 失败：%s\n", tenant, id, msg)
		os.Exit(1)
	}
	if status == "shredded" {
		if logAudit {
			audit(db, tenant, action, table, ticket, "denied", `{"reason":"shredded"}`)
		}
		fmt.Printf("读 %s id=%d → 失败：租户 %s 已 shredded，DEK 已销毁，密文永久不可解\n", tenant, id, tenant)
		os.Exit(1)
	}
	var wrapped sql.NullString
	var blob []byte
	var amount int
	err = db.QueryRow(`SELECT wrapped_dek FROM dek_meta WHERE tenant_id=$1`, tenant).Scan(&wrapped)
	if err != nil || !wrapped.Valid {
		if logAudit {
			audit(db, tenant, action, table, ticket, "denied", `{"reason":"dek_destroyed"}`)
		}
		fmt.Printf("读 %s id=%d（来源 %s）→ 失败：wrapped_dek 为 NULL（DEK 已销毁），密文仍在也解不开\n", tenant, id, table)
		os.Exit(1)
	}
	err = db.QueryRow(fmt.Sprintf(`SELECT email, amount FROM %s WHERE tenant_id=$1 AND id=$2`, table), tenant, id).Scan(&blob, &amount)
	if err == sql.ErrNoRows {
		fmt.Printf("读 %s id=%d（来源 %s）→ 失败：该行不存在\n", tenant, id, table)
		os.Exit(1)
	}
	must(err)
	dek, err := vaultDecrypt(tenant, wrapped.String)
	if err != nil {
		if logAudit {
			audit(db, tenant, action, table, ticket, "error", `{"reason":"vault_unavailable"}`)
		}
		fmt.Printf("读 %s id=%d（来源 %s）→ 失败：解包 DEK 失败：%v\n", tenant, id, table, err)
		os.Exit(1)
	}
	g, err := newGCM(dek)
	must(err)
	plain, err := open(g, blob, aad(tenant))
	if err != nil {
		fmt.Printf("读 %s id=%d → 失败：%v\n", tenant, id, err)
		os.Exit(1)
	}
	if logAudit {
		audit(db, tenant, action, table, ticket, "ok", fmt.Sprintf(`{"id":%d}`, id))
	}
	fmt.Printf("读 %s id=%d（来源 %s）→ 成功：email=%s amount=%d\n", tenant, id, table, plain, amount)
}

func cmdRead() {
	fs := flag.NewFlagSet("read", flag.ExitOnError)
	tenant := fs.String("tenant", "t-001", "")
	id := fs.Int64("id", 1, "")
	backup := fs.Bool("backup", false, "")
	fs.Parse(os.Args[2:])
	db := openDB()
	defer db.Close()
	if *backup {
		// 备份检查走平台侧路径：不看 tenant.status，只看密文和密钥还在不在
		inspectBackupRow(db, *tenant, *id)
		return
	}
	readRow(db, "records", *tenant, *id, "read", "", true)
}

func inspectBackupRow(db *sql.DB, tenant string, id int64) {
	var wrapped sql.NullString
	var blob []byte
	var amount int
	err := db.QueryRow(`SELECT d.wrapped_dek, b.email, b.amount FROM records_backup b
		JOIN dek_meta d ON d.tenant_id=b.tenant_id WHERE b.tenant_id=$1 AND b.id=$2`, tenant, id).Scan(&wrapped, &blob, &amount)
	if err == sql.ErrNoRows {
		fmt.Printf("检查备份 %s id=%d → 备份里没有这一行\n", tenant, id)
		return
	}
	must(err)
	if !wrapped.Valid {
		audit(db, tenant, "inspect_backup", "records_backup", "", "denied", `{"reason":"dek_destroyed"}`)
		fmt.Printf("检查备份 %s id=%d → 密文仍在（%d 字节），但 wrapped_dek 为 NULL：DEK 已销毁，解不开\n", tenant, id, len(blob))
		return
	}
	dek, err := vaultDecrypt(tenant, wrapped.String)
	if err != nil {
		fmt.Printf("检查备份 %s id=%d → 解包 DEK 失败：%v\n", tenant, id, err)
		return
	}
	g, err := newGCM(dek)
	must(err)
	plain, err := open(g, blob, aad(tenant))
	if err != nil {
		fmt.Printf("检查备份 %s id=%d → 解密失败：%v\n", tenant, id, err)
		return
	}
	audit(db, tenant, "inspect_backup", "records_backup", "", "ok", fmt.Sprintf(`{"id":%d}`, id))
	fmt.Printf("检查备份 %s id=%d → 主库删了，但备份副本仍可解密：email=%s amount=%d（%d 字节密文）\n", tenant, id, plain, amount, len(blob))
}

// ---------- export ----------

type part struct {
	No     int    `json:"part_no"`
	Rows   int    `json:"rows"`
	SHA256 string `json:"sha256"`
	LastID int64  `json:"last_id"`
}

type manifest struct {
	Tenant      string `json:"tenant"`
	Mode        string `json:"mode"`
	Page        int    `json:"page"`
	SnapshotMax int64  `json:"snapshot_max"`
	LastID      int64  `json:"last_id"`
	Complete    bool   `json:"complete"`
	TotalRows   int    `json:"total_rows"`
	Parts       []part `json:"parts"`
}

func cmdExport() {
	fs := flag.NewFlagSet("export", flag.ExitOnError)
	tenant := fs.String("tenant", "t-001", "")
	pageSize := fs.Int("page", 5000, "")
	outDir := fs.String("out", "/work/export", "")
	mode := fs.String("mode", "keyset", "keyset|offset")
	stopAfter := fs.Int("stop-after", 0, "模拟中断：写完第 N 个 part 退出")
	resume := fs.Bool("resume", false, "从 manifest.json 的 last_id 续传")
	fs.Parse(os.Args[2:])

	db := openDB()
	defer db.Close()
	must(os.MkdirAll(*outDir, 0o755))
	mpath := filepath.Join(*outDir, "manifest.json")
	m := manifest{Tenant: *tenant, Mode: *mode, Page: *pageSize}
	if *resume {
		b, err := os.ReadFile(mpath)
		must(err)
		must(json.Unmarshal(b, &m))
		if m.Complete {
			fmt.Printf("resume：manifest 已完成 parts=%d total_rows=%d，不重复导出（重投幂等）\n", len(m.Parts), m.TotalRows)
			return
		}
		fmt.Printf("resume：读取 manifest，已有 parts=%d last_id=%d snapshot_max=%d，继续下一 part\n", len(m.Parts), m.LastID, m.SnapshotMax)
	} else {
		must(db.QueryRow(`SELECT COALESCE(MAX(id),0) FROM records WHERE tenant_id=$1`, *tenant).Scan(&m.SnapshotMax))
	}

	// 解包一次 DEK，供整次导出复用
	var wrapped string
	must(db.QueryRow(`SELECT wrapped_dek FROM dek_meta WHERE tenant_id=$1 AND wrapped_dek IS NOT NULL`, *tenant).Scan(&wrapped))
	dek, err := vaultDecrypt(*tenant, wrapped)
	must(err)
	g, err := newGCM(dek)
	must(err)

	afterID := m.LastID
	for {
		partNo := len(m.Parts) + 1
		var rows *sql.Rows
		if *mode == "offset" {
			rows, err = db.Query(`SELECT id, email, amount FROM records WHERE tenant_id=$1 ORDER BY id LIMIT $2 OFFSET $3`,
				*tenant, *pageSize, len(m.Parts)*(*pageSize))
		} else {
			rows, err = db.Query(`SELECT id, email, amount FROM records
				WHERE tenant_id=$1 AND id>$2 AND id<=$3 ORDER BY id LIMIT $4`,
				*tenant, afterID, m.SnapshotMax, *pageSize)
		}
		must(err)
		var buf bytes.Buffer
		w := csv.NewWriter(&buf)
		n := 0
		var last int64
		for rows.Next() {
			var id int64
			var blob []byte
			var amount int
			must(rows.Scan(&id, &blob, &amount))
			plain, err := open(g, blob, aad(*tenant))
			must(err)
			must(w.Write([]string{strconv.FormatInt(id, 10), maskEmail(string(plain)), strconv.Itoa(amount)}))
			n++
			last = id
		}
		rows.Close()
		must(w.Error())
		w.Flush()
		if n == 0 {
			m.Complete = true
			break
		}
		sum := sha256.Sum256(buf.Bytes())
		sha := hex.EncodeToString(sum[:])
		p := part{No: partNo, Rows: n, SHA256: sha, LastID: last}
		m.Parts = append(m.Parts, p)
		m.TotalRows += n
		m.LastID = last
		afterID = last
		must(os.WriteFile(filepath.Join(*outDir, fmt.Sprintf("part-%04d.csv", partNo)), buf.Bytes(), 0o644))
		if n < *pageSize {
			m.Complete = true
		}
		b, _ := json.MarshalIndent(m, "", "  ")
		must(os.WriteFile(mpath, b, 0o644))
		fmt.Printf("part%d rows=%d sha256[:8]=%s lastID=%d\n", p.No, p.Rows, sha[:8], p.LastID)
		if *stopAfter > 0 && len(m.Parts) >= *stopAfter && !m.Complete {
			fmt.Printf("模拟中断：已写 %d 个 part（共 %d 行），进程退出；manifest 记着 last_id=%d\n", len(m.Parts), m.TotalRows, m.LastID)
			return
		}
		if m.Complete {
			break
		}
	}
	b, _ := json.MarshalIndent(m, "", "  ")
	must(os.WriteFile(mpath, b, 0o644))
	fmt.Printf("导出完成：parts=%d total_rows=%d complete=%v\n", len(m.Parts), m.TotalRows, m.Complete)
}

// ---------- 删除：dry-run / 申请 / 执行 / 取消 / 终结 ----------

func cmdShredPlan() {
	fs := flag.NewFlagSet("shred-plan", flag.ExitOnError)
	tenant := fs.String("tenant", "t-002", "")
	fs.Parse(os.Args[2:])
	db := openDB()
	defer db.Close()
	var status string
	must(db.QueryRow(`SELECT status FROM tenant WHERE tenant_id=$1`, *tenant).Scan(&status))
	fmt.Printf("[shred-plan] tenant=%s dry-run=true status=%s（不改任何数据）\n", *tenant, status)
	rows, err := db.Query(`SELECT asset_id, store, delete_rule, encrypted, COALESCE(retention_days,0) FROM data_asset ORDER BY asset_id`)
	must(err)
	var assets [][5]string
	for rows.Next() {
		var id, store, rule string
		var enc bool
		var ret int
		must(rows.Scan(&id, &store, &rule, &enc, &ret))
		table := id
		var cnt int
		if id == "audit_log" {
			_ = db.QueryRow(`SELECT count(*) FROM audit_log WHERE tenant_id=$1`, *tenant).Scan(&cnt)
		} else {
			must(db.QueryRow(fmt.Sprintf(`SELECT count(*) FROM %s WHERE tenant_id=$1`, table), *tenant).Scan(&cnt))
		}
		assets = append(assets, [5]string{id, store, rule, strconv.FormatBool(enc), fmt.Sprintf("%d", cnt)})
	}
	rows.Close()
	for _, a := range assets {
		fmt.Printf("  asset=%-18s store=%-28s delete_rule=%-12s encrypted=%-5s rows=%s\n", a[0], a[1], a[2], a[3], a[4])
	}
	fmt.Println("  L4 records_backup：不逐行删，finalize 时销毁 Vault Transit 密钥让历史密文不可解（保留期 35 天）")
	audit(db, *tenant, "shred_plan", "all_assets", "", "ok", `{"dry_run":true}`)
}

func cmdShredRequest() {
	fs := flag.NewFlagSet("shred-request", flag.ExitOnError)
	tenant := fs.String("tenant", "t-002", "")
	grace := fs.Duration("grace", 30*time.Second, "")
	approvedBy := fs.String("approved-by", "", "")
	ticket := fs.String("ticket", "", "")
	fs.Parse(os.Args[2:])
	if *approvedBy == "" || *approvedBy == actor {
		fmt.Printf("shred-request 拒绝：双人复核失败（申请人=%s 复核人=%s，必须是不同的人）\n", actor, *approvedBy)
		os.Exit(1)
	}
	if *ticket == "" {
		fmt.Println("shred-request 拒绝：缺工单号 --ticket")
		os.Exit(1)
	}
	db := openDB()
	defer db.Close()
	var status string
	must(db.QueryRow(`SELECT status FROM tenant WHERE tenant_id=$1`, *tenant).Scan(&status))
	if status != "active" {
		fmt.Printf("shred-request 拒绝：tenant %s 当前状态 %s，不是 active\n", *tenant, status)
		os.Exit(1)
	}
	var seq int
	must(db.QueryRow(`SELECT count(*) FROM delete_task WHERE tenant_id=$1`, *tenant).Scan(&seq))
	taskID := fmt.Sprintf("del-%s-%s-%d", time.Now().UTC().Format("20060102"), *tenant, seq+1)
	var sched string
	must(db.QueryRow(`INSERT INTO delete_task(task_id,tenant_id,status,requested_by,approved_by,ticket_no,scheduled_at,detail)
		VALUES($1,$2,'pending_shred',$3,$4,$5, now() + make_interval(secs => $6), $7::jsonb)
		RETURNING to_char(scheduled_at at time zone 'UTC','YYYY-MM-DD"T"HH24:MI:SS"Z"')`,
		taskID, *tenant, actor, *approvedBy, *ticket, grace.Seconds(),
		fmt.Sprintf(`{"grace_seconds":%d,"ticket":"%s"}`, int(grace.Seconds()), *ticket)).Scan(&sched))
	_, err := db.Exec(`UPDATE tenant SET status='pending_shred' WHERE tenant_id=$1`, *tenant)
	must(err)
	audit(db, *tenant, "shred_request", taskID, *ticket, "ok", fmt.Sprintf(`{"approved_by":"%s","grace":"%s"}`, *approvedBy, grace.String()))
	fmt.Printf("shred-request 已受理：task=%s tenant=%s status=pending_shred scheduled_at=%s approved_by=%s\n", taskID, *tenant, sched, *approvedBy)
}

func cmdDeleteExecute() {
	fs := flag.NewFlagSet("delete-execute", flag.ExitOnError)
	taskID := fs.String("task", "", "")
	fs.Parse(os.Args[2:])
	db := openDB()
	defer db.Close()
	var tenant, status string
	must(db.QueryRow(`SELECT tenant_id, status FROM delete_task WHERE task_id=$1`, *taskID).Scan(&tenant, &status))
	if status != "pending_shred" {
		fmt.Printf("delete-execute 拒绝：task %s 状态 %s\n", *taskID, status)
		os.Exit(1)
	}
	tx, err := db.Begin()
	must(err)
	var xid string
	must(tx.QueryRow(`SELECT pg_current_xact_id()::text`).Scan(&xid))
	nRec, err := tx.Exec(`DELETE FROM records WHERE tenant_id=$1`, tenant)
	must(err)
	nIdx, err := tx.Exec(`DELETE FROM records_index WHERE tenant_id=$1`, tenant)
	must(err)
	nDw, err := tx.Exec(`DELETE FROM warehouse_dim_user WHERE tenant_id=$1`, tenant)
	must(err)
	rc, _ := nRec.RowsAffected()
	ic, _ := nIdx.RowsAffected()
	dc, _ := nDw.RowsAffected()
	var backupCnt int
	must(tx.QueryRow(`SELECT count(*) FROM records_backup WHERE tenant_id=$1`, tenant).Scan(&backupCnt))
	detail := fmt.Sprintf(`{
		"receipts":[
			{"layer":"L1","asset":"records","action":"hard_delete","rows":%d,"evidence":"xid=%s"},
			{"layer":"L2","asset":"records_index","action":"delete_by_tenant","rows":%d},
			{"layer":"L3","asset":"warehouse_dim_user","action":"delete_by_tenant","rows":%d},
			{"layer":"L4","asset":"records_backup","action":"crypto_shred_pending","rows":%d,"policy":"retain 35d / destroy DEK"}
		]}`, rc, xid, ic, dc, backupCnt)
	_, err = tx.Exec(`UPDATE delete_task SET status='deleted_pending_key', detail = detail || $1::jsonb WHERE task_id=$2`, detail, *taskID)
	must(err)
	must(tx.Commit())
	fmt.Printf("delete-execute task=%s tenant=%s\n", *taskID, tenant)
	fmt.Printf("  L1 records             hard_delete    rows=%d evidence=xid=%s\n", rc, xid)
	fmt.Printf("  L2 records_index       delete_by_tenant rows=%d\n", ic)
	fmt.Printf("  L3 warehouse_dim_user  delete_by_tenant rows=%d\n", dc)
	fmt.Printf("  L4 records_backup      retained rows=%d → 等 finalize 销毁密钥（备份保留期 35 天）\n", backupCnt)
	audit(db, tenant, "delete_execute", *taskID, "", "ok", fmt.Sprintf(`{"records":%d,"index":%d,"warehouse":%d,"backup_retained":%d,"xid":"%s"}`, rc, ic, dc, backupCnt, xid))
}

func cmdShredCancel() {
	fs := flag.NewFlagSet("shred-cancel", flag.ExitOnError)
	taskID := fs.String("task", "", "")
	fs.Parse(os.Args[2:])
	db := openDB()
	defer db.Close()
	var tenant, status string
	var expired bool
	err := db.QueryRow(`SELECT tenant_id, status, scheduled_at <= now() FROM delete_task WHERE task_id=$1`, *taskID).Scan(&tenant, &status, &expired)
	if err != nil {
		fmt.Printf("shred-cancel 失败：找不到 task %s\n", *taskID)
		os.Exit(1)
	}
	if status != "pending_shred" {
		fmt.Printf("shred-cancel 拒绝：task %s 状态为 %s（只有 pending_shred 且尚未执行删除的任务能取消）\n", *taskID, status)
		os.Exit(1)
	}
	if expired {
		fmt.Printf("shred-cancel 拒绝：task %s 冷静期已过\n", *taskID)
		os.Exit(1)
	}
	tx, err := db.Begin()
	must(err)
	_, err = tx.Exec(`UPDATE delete_task SET status='cancelled', finished_at=now() WHERE task_id=$1`, *taskID)
	must(err)
	_, err = tx.Exec(`UPDATE tenant SET status='active' WHERE tenant_id=$1`, tenant)
	must(err)
	must(tx.Commit())
	audit(db, tenant, "shred_cancel", *taskID, "", "ok", `{"status":"cancelled"}`)
	fmt.Printf("shred-cancel 成功：task=%s tenant=%s status=cancelled，租户状态恢复 active\n", *taskID, tenant)
}

func cmdShredFinalize() {
	fs := flag.NewFlagSet("shred-finalize", flag.ExitOnError)
	taskID := fs.String("task", "", "")
	approvedBy := fs.String("approved-by", "", "")
	fs.Parse(os.Args[2:])
	if *approvedBy == "" || *approvedBy == actor {
		fmt.Printf("shred-finalize 拒绝：双人复核失败（审批人=%s 执行人=%s）\n", *approvedBy, actor)
		os.Exit(1)
	}
	db := openDB()
	defer db.Close()
	var tenant, status string
	var remainSec int
	err := db.QueryRow(`SELECT tenant_id, status, EXTRACT(EPOCH FROM (scheduled_at - now()))::int FROM delete_task WHERE task_id=$1`, *taskID).Scan(&tenant, &status, &remainSec)
	if err != nil {
		fmt.Printf("shred-finalize 失败：找不到 task %s\n", *taskID)
		os.Exit(1)
	}
	if status != "deleted_pending_key" && status != "pending_shred" {
		fmt.Printf("shred-finalize 拒绝：task %s 状态为 %s\n", *taskID, status)
		os.Exit(1)
	}
	if remainSec > 0 {
		fmt.Printf("shred-finalize 拒绝：冷静期还剩 %d 秒，可以 cancel；到点后再执行\n", remainSec)
		os.Exit(1)
	}
	// 1) 允许删除并销毁 Vault Transit 里的租户密钥
	code, body, err := vaultDo("POST", vaultPath(tenant)+"/config", map[string]any{"deletion_allowed": true})
	must(err)
	if code >= 400 {
		fmt.Printf("shred-finalize 失败：vault config HTTP %d %s\n", code, strings.TrimSpace(string(body)))
		os.Exit(1)
	}
	code, body, err = vaultDo("DELETE", vaultPath(tenant), nil)
	must(err)
	if code >= 400 {
		fmt.Printf("shred-finalize 失败：vault delete key HTTP %d %s\n", code, strings.TrimSpace(string(body)))
		os.Exit(1)
	}
	// 2) 删除包裹记录、标记租户 shredded、写回执
	tx, err := db.Begin()
	must(err)
	_, err = tx.Exec(`UPDATE dek_meta SET wrapped_dek=NULL, shredded_at=now() WHERE tenant_id=$1`, tenant)
	must(err)
	_, err = tx.Exec(`UPDATE tenant SET status='shredded' WHERE tenant_id=$1`, tenant)
	must(err)
	detail := fmt.Sprintf(`{"key_receipt":{"asset":"vault-transit/tenant-dek-%s","action":"delete_key","http":%d,"at":"%s"}}`,
		tenant, code, time.Now().UTC().Format(time.RFC3339))
	_, err = tx.Exec(`UPDATE delete_task SET status='shredded', finished_at=now(), detail = detail || $1::jsonb WHERE task_id=$2`, detail, *taskID)
	must(err)
	must(tx.Commit())
	audit(db, tenant, "shred_finalize", *taskID, "", "ok", fmt.Sprintf(`{"vault_delete_http":%d}`, code))
	fmt.Printf("shred-finalize 完成：task=%s tenant=%s\n", *taskID, tenant)
	fmt.Printf("  Vault DELETE /v1/transit/keys/tenant-dek-%s → HTTP %d\n", tenant, code)
	fmt.Printf("  dek_meta.wrapped_dek = NULL, shredded_at = now()；tenant.status = shredded\n")
}

// ---------- 数据驻留 / 跨租户访问 / 审计 ----------

func cmdRoute() {
	fs := flag.NewFlagSet("route", flag.ExitOnError)
	tenant := fs.String("tenant", "t-001", "")
	fs.Parse(os.Args[2:])
	db := openDB()
	defer db.Close()
	var region, class string
	err := db.QueryRow(`SELECT region, residency_class FROM tenant_region WHERE tenant_id=$1`, *tenant).Scan(&region, &class)
	if err == sql.ErrNoRows {
		audit(db, *tenant, "route", "tenant_region", "", "denied", `{"reason":"no_region_mapping"}`)
		fmt.Printf("route tenant=%s 拒绝（fail-closed）：tenant_region 无映射，不默认落主 region\n", *tenant)
		os.Exit(1)
	}
	must(err)
	audit(db, *tenant, "route", "tenant_region", "", "ok", fmt.Sprintf(`{"region":"%s"}`, region))
	fmt.Printf("route tenant=%s → region=%s residency_class=%s\n", *tenant, region, class)
}

func cmdCrossRead() {
	fs := flag.NewFlagSet("cross-read", flag.ExitOnError)
	tenant := fs.String("tenant", "t-001", "")
	id := fs.Int64("id", 1, "")
	ticket := fs.String("ticket", "", "")
	fs.Parse(os.Args[2:])
	if *ticket == "" {
		db := openDB()
		defer db.Close()
		audit(db, *tenant, "cross_read", "records", "", "denied", `{"reason":"missing_ticket"}`)
		fmt.Printf("cross-read 拒绝：跨租户操作必须带工单号（actor=%s tenant=%s）\n", actor, *tenant)
		os.Exit(1)
	}
	db := openDB()
	defer db.Close()
	audit(db, *tenant, "cross_read", "records", *ticket, "ok", fmt.Sprintf(`{"id":%d}`, *id))
	fmt.Printf("cross-read 放行：actor=%s tenant=%s ticket=%s\n", actor, *tenant, *ticket)
	readRow(db, "records", *tenant, *id, "cross_read", *ticket, false)
}

func cmdAudit() {
	fs := flag.NewFlagSet("audit", flag.ExitOnError)
	tenant := fs.String("tenant", "t-002", "")
	fs.Parse(os.Args[2:])
	db := openDB()
	defer db.Close()
	rows, err := db.Query(`SELECT id, to_char(ts at time zone 'UTC','HH24:MI:SS'),
		actor, action, ticket_no, result FROM audit_log WHERE tenant_id=$1 ORDER BY id`, *tenant)
	must(err)
	defer rows.Close()
	fmt.Printf("%-4s %-9s %-8s %-16s %-14s %s\n", "id", "ts(UTC)", "actor", "action", "ticket", "result")
	for rows.Next() {
		var id int
		var ts, actor, action, ticket, result string
		must(rows.Scan(&id, &ts, &actor, &action, &ticket, &result))
		fmt.Printf("%-4d %-9s %-8s %-16s %-14s %s\n", id, ts, actor, action, ticket, result)
	}
	var n int
	must(db.QueryRow(`SELECT count(*) FROM audit_log WHERE tenant_id=$1`, *tenant).Scan(&n))
	fmt.Printf("合计 tenant=%s 审计事件 %d 条（查询按 tenant_id 过滤）\n", *tenant, n)
}

func cmdAuditAll() {
	db := openDB()
	defer db.Close()
	rows, err := db.Query(`SELECT id, actor, tenant_id, action, ticket_no, result FROM audit_log ORDER BY id`)
	must(err)
	defer rows.Close()
	fmt.Printf("%-4s %-8s %-7s %-16s %-14s %s\n", "id", "actor", "tenant", "action", "ticket", "result")
	for rows.Next() {
		var id int
		var actor, tenant, action, ticket, result string
		must(rows.Scan(&id, &actor, &tenant, &action, &ticket, &result))
		fmt.Printf("%-4d %-8s %-7s %-16s %-14s %s\n", id, actor, tenant, action, ticket, result)
	}
}

func main() {
	if len(os.Args) < 2 {
		fmt.Println("usage: saasctl <init|status|read|read-backup|export|shred-plan|shred-request|delete-execute|shred-cancel|shred-finalize|route|cross-read|audit|audit-all>")
		os.Exit(2)
	}
	switch os.Args[1] {
	case "init":
		cmdInit()
	case "status":
		cmdStatus()
	case "read":
		cmdRead()
	case "export":
		cmdExport()
	case "shred-plan":
		cmdShredPlan()
	case "shred-request":
		cmdShredRequest()
	case "delete-execute":
		cmdDeleteExecute()
	case "shred-cancel":
		cmdShredCancel()
	case "shred-finalize":
		cmdShredFinalize()
	case "route":
		cmdRoute()
	case "cross-read":
		cmdCrossRead()
	case "audit":
		cmdAudit()
	case "audit-all":
		cmdAuditAll()
	default:
		fmt.Println("unknown command:", os.Args[1])
		os.Exit(2)
	}
}
