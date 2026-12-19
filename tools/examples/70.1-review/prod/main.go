// 70.1 生产版：内容发布 + 审核回调服务（MySQL 8 + Redis + mock 机审 HTTP）。
// 只依赖 Go 标准库与 go-sql-driver/mysql，方便在 golang:1.27.1-bookworm 容器里直接跑。
package main

import (
	"bufio"
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	_ "github.com/go-sql-driver/mysql"
)

type rule struct {
	from []string
	to   string
	vis  string
}

// 回调结果 -> 合法起始状态（条件更新的 WHERE）。表里拆成 appealing 两跳，
// 这里把申诉受理 + 复审通过合并为 review_pass 一步。
var rules = map[string]rule{
	"machine_pass":       {[]string{"machine_reviewing"}, "published", "public"},
	"machine_uncertain":  {[]string{"machine_reviewing"}, "human_reviewing", "private"},
	"machine_reject":     {[]string{"machine_reviewing"}, "rejected", "private"},
	"post_review_reject": {[]string{"published"}, "rejected", "private"},
	"human_pass":         {[]string{"human_reviewing"}, "published", "public"},
	"human_reject":       {[]string{"human_reviewing"}, "rejected", "private"},
	"review_pass":        {[]string{"rejected"}, "published", "public"},
}

type callback struct {
	AuditID   string `json:"audit_id"`
	ContentID int64  `json:"content_id"`
	Result    string `json:"result"`
	Ts        int64  `json:"ts"`
	Sig       string `json:"sig"`
}

type service struct {
	db         *sql.DB
	redisAddr  string
	mockURL    string
	secret     []byte
	selfURL    string
	mockClient *http.Client
	selfClient *http.Client
}

func env(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func sign(secret []byte, auditID string, contentID int64, result string, ts int64) string {
	m := hmac.New(sha256.New, secret)
	fmt.Fprintf(m, "%s|%d|%s|%d", auditID, contentID, result, ts)
	return hex.EncodeToString(m.Sum(nil))
}

// ---- 最小 RESP 客户端：只用来执行 SET NX PX / GET / DEL / PING ----

func redisCmd(addr string, args ...string) (string, bool, error) {
	conn, err := net.DialTimeout("tcp", addr, 500*time.Millisecond)
	if err != nil {
		return "", false, err
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(800 * time.Millisecond))
	var b strings.Builder
	fmt.Fprintf(&b, "*%d\r\n", len(args))
	for _, a := range args {
		fmt.Fprintf(&b, "$%d\r\n%s\r\n", len(a), a)
	}
	if _, err := io.WriteString(conn, b.String()); err != nil {
		return "", false, err
	}
	r := bufio.NewReader(conn)
	line, err := r.ReadString('\n')
	if err != nil {
		return "", false, err
	}
	line = strings.TrimRight(line, "\r\n")
	if strings.HasPrefix(line, "-") {
		return "", false, errors.New(line[1:])
	}
	if strings.HasPrefix(line, "$") {
		n, _ := strconv.Atoi(line[1:])
		if n < 0 {
			return "", true, nil // nil bulk：键不存在 / SET NX 没有抢到
		}
		buf := make([]byte, n+2)
		if _, err := io.ReadFull(r, buf); err != nil {
			return "", false, err
		}
		return string(buf[:n]), false, nil
	}
	return strings.TrimPrefix(line, ":"), false, nil
}

func (s *service) switchMode() string {
	v, isNil, err := redisCmd(s.redisAddr, "GET", "audit:switch:mode")
	if err != nil || isNil || v == "" {
		return "normal"
	}
	return v
}

// ---- 公共入口 ----

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func (s *service) handleCallback(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, 405, map[string]string{"status": "method_not_allowed"})
		return
	}
	var cb callback
	if err := json.NewDecoder(r.Body).Decode(&cb); err != nil {
		writeJSON(w, 400, map[string]string{"status": "bad_json"})
		return
	}
	now := time.Now().Unix()
	if cb.Ts < now-300 || cb.Ts > now+300 {
		log.Printf("WARN 回调时间戳越界 audit_id=%s ts=%d now=%d", cb.AuditID, cb.Ts, now)
		writeJSON(w, 401, map[string]string{"status": "stale_timestamp"})
		return
	}
	want := sign(s.secret, cb.AuditID, cb.ContentID, cb.Result, cb.Ts)
	if !hmac.Equal([]byte(cb.Sig), []byte(want)) {
		log.Printf("WARN 验签失败 audit_id=%s", cb.AuditID)
		writeJSON(w, 401, map[string]string{"status": "bad_signature"})
		return
	}

	// 第一层：Redis 短窗口去重（挂了就落到 MySQL 唯一键，不阻塞业务）。
	dedupKey := "audit:dedup:" + cb.AuditID
	_, isNil, err := redisCmd(s.redisAddr, "SET", dedupKey, "1", "NX", "PX", "86400000")
	if err != nil {
		log.Printf("WARN Redis 去重不可用，回退 MySQL 唯一键：%v", err)
	} else if isNil {
		writeJSON(w, 200, map[string]string{"status": "redis_duplicate"})
		return
	}

	// 第二层：MySQL 去重表唯一键（audit_id 是主键）。
	res, err := s.db.Exec(`INSERT IGNORE INTO audit_callback_dedup (audit_id, content_id, result) VALUES (?,?,?)`,
		cb.AuditID, cb.ContentID, cb.Result)
	if err != nil {
		log.Printf("ERR 写去重表失败：%v", err)
		writeJSON(w, 500, map[string]string{"status": "db_error"})
		return
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		writeJSON(w, 200, map[string]string{"status": "mysql_duplicate"})
		return
	}

	// 第三层：条件更新（LEFT JOIN 无，纯 WHERE 状态集）。
	rulesRow, ok := rules[cb.Result]
	if !ok {
		writeJSON(w, 400, map[string]string{"status": "unknown_result"})
		return
	}
	placeholders := make([]string, len(rulesRow.from))
	args := []any{rulesRow.to, rulesRow.vis, cb.ContentID}
	for i, st := range rulesRow.from {
		placeholders[i] = "?"
		args = append(args, st)
	}
	q := fmt.Sprintf(`UPDATE content_state SET status=?, visibility=?, version=version+1
		WHERE content_id=? AND status IN (%s)`, strings.Join(placeholders, ","))
	upd, err := s.db.Exec(q, args...)
	if err != nil {
		log.Printf("ERR 条件更新失败：%v", err)
		writeJSON(w, 500, map[string]string{"status": "db_error"})
		return
	}
	affected, _ := upd.RowsAffected()
	if affected == 1 {
		writeJSON(w, 200, map[string]any{
			"status": "applied", "affected": 1, "to": rulesRow.to, "visibility": rulesRow.vis,
		})
		return
	}

	// affected=0：区分「终态冲突」与「早到（前置状态还没就绪）」。
	var curStatus string
	err = s.db.QueryRow(`SELECT status FROM content_state WHERE content_id=?`, cb.ContentID).Scan(&curStatus)
	if err != nil || curStatus == "uploaded" {
		// 行不存在或还停在 uploaded：前置未就绪（早到），允许调用方稍后重试（撤销去重占位）。
		_, _ = s.db.Exec(`DELETE FROM audit_callback_dedup WHERE audit_id=?`, cb.AuditID)
		_, _, _ = redisCmd(s.redisAddr, "DEL", dedupKey)
		msg := "早到：前置状态未就绪，已撤销去重占位，稍后重试"
		writeJSON(w, 503, map[string]any{"status": "early", "affected": 0, "current": curStatus, "msg": msg})
		return
	}
	writeJSON(w, 200, map[string]any{"status": "stale", "affected": 0, "current": curStatus})
}

// 审核通过后的「出流」：每次从状态派生可见性，不信任缓存。
func (s *service) handleContentGet(w http.ResponseWriter, r *http.Request) {
	idStr := strings.TrimPrefix(r.URL.Path, "/content/")
	id, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil {
		writeJSON(w, 400, map[string]string{"status": "bad_id"})
		return
	}
	var status, vis string
	err = s.db.QueryRow(`SELECT status, visibility FROM content_state WHERE content_id=?`, id).Scan(&status, &vis)
	if err == sql.ErrNoRows {
		writeJSON(w, 404, map[string]string{"status": "not_found"})
		return
	}
	if err != nil {
		writeJSON(w, 500, map[string]string{"status": "db_error"})
		return
	}
	viewer := r.URL.Query().Get("viewer")
	visible := vis == "public" || (viewer == "author" && vis != "hidden")
	writeJSON(w, 200, map[string]any{
		"content_id": id, "status": status, "visibility": vis,
		"viewer": viewer, "visible": visible,
	})
}

func (s *service) handleAdminSwitch(w http.ResponseWriter, r *http.Request) {
	mode := r.URL.Query().Get("mode")
	if mode != "normal" && mode != "safe" {
		writeJSON(w, 400, map[string]string{"status": "mode 只能是 normal 或 safe"})
		return
	}
	_, _, err := redisCmd(s.redisAddr, "SET", "audit:switch:mode", mode)
	if err != nil {
		writeJSON(w, 503, map[string]string{"status": "redis_error"})
		return
	}
	log.Printf("切换审核发布开关 mode=%s", mode)
	writeJSON(w, 200, map[string]string{"status": "ok", "mode": mode})
}

func (s *service) handleContentCreate(w http.ResponseWriter, r *http.Request) {
	authorID, _ := strconv.ParseInt(r.URL.Query().Get("author_id"), 10, 64)
	if authorID == 0 {
		authorID = 1
	}
	fault := r.URL.Query().Get("fault")
	tx, err := s.db.Begin()
	if err != nil {
		writeJSON(w, 500, map[string]string{"status": "db_error"})
		return
	}
	res, err := tx.Exec(`INSERT INTO content_state (author_id, status, visibility) VALUES (?, 'uploaded', 'private')`, authorID)
	if err != nil {
		_ = tx.Rollback()
		writeJSON(w, 500, map[string]string{"status": "db_error"})
		return
	}
	contentID, _ := res.LastInsertId()
	// 状态落库与 outbox 任务同一事务：要么都有，要么都没有。
	if _, err := tx.Exec(`INSERT INTO content_outbox (content_id, topic, payload) VALUES (?, 'audit', ?)`,
		contentID, fmt.Sprintf("content_id=%d", contentID)); err != nil {
		_ = tx.Rollback()
		writeJSON(w, 500, map[string]string{"status": "db_error"})
		return
	}
	if err := tx.Commit(); err != nil {
		writeJSON(w, 500, map[string]string{"status": "db_error"})
		return
	}
	// outbox 投递：这里直接推进到 machine_reviewing（真实系统由 outbox worker 投 Kafka）。
	_, _ = s.db.Exec(`UPDATE content_state SET status='machine_reviewing', version=version+1
		WHERE content_id=? AND status='uploaded'`, contentID)
	_, _ = s.db.Exec(`UPDATE content_outbox SET status='sent' WHERE content_id=? AND topic='audit'`, contentID)

	// 调 mock 机审（HTTP 同步 + 异步回调的简化：这里拿到结果后走真实回调入口）。
	result, auditNote := "uncertain", ""
	u := fmt.Sprintf("%s?content_id=%d", s.mockURL, contentID)
	if fault != "" {
		u += "&fault=" + url.QueryEscape(fault)
	}
	resp, err := s.mockClient.Get(u)
	if err != nil {
		auditNote = "机审超时/不可达，保守转人审：" + err.Error()
	} else {
		body, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if resp.StatusCode != 200 {
			auditNote = fmt.Sprintf("机审返回 HTTP %d，保守转人审", resp.StatusCode)
		} else {
			var mr struct {
				Result string `json:"result"`
			}
			if json.Unmarshal(body, &mr) == nil && mr.Result != "" {
				result = mr.Result
			}
		}
	}
	if s.switchMode() == "safe" && result == "pass" {
		result = "uncertain"
		auditNote = "开关 safe：通过也先转人审"
	}
	kind := "machine_uncertain"
	switch result {
	case "pass":
		kind = "machine_pass"
	case "reject":
		kind = "machine_reject"
	}

	// 构造带签名的回调，走公网入口 /callback（验签 -> 去重 -> 条件更新）。
	auditID := fmt.Sprintf("m-%d-%d", contentID, time.Now().UnixNano())
	ts := time.Now().Unix()
	cb := callback{AuditID: auditID, ContentID: contentID, Result: kind, Ts: ts,
		Sig: sign(s.secret, auditID, contentID, kind, ts)}
	payload, _ := json.Marshal(cb)
	cbResp, err := s.selfClient.Post(s.selfURL+"/callback", "application/json", bytes.NewReader(payload))
	cbStatus := ""
	if err != nil {
		cbStatus = "http_error:" + err.Error()
	} else {
		b, _ := io.ReadAll(cbResp.Body)
		cbResp.Body.Close()
		cbStatus = strings.TrimSpace(string(b))
	}
	var status, vis string
	_ = s.db.QueryRow(`SELECT status, visibility FROM content_state WHERE content_id=?`, contentID).Scan(&status, &vis)
	writeJSON(w, 200, map[string]any{
		"content_id": contentID, "audit_id": auditID, "machine_result": result,
		"callback": cbStatus, "status": status, "visibility": vis, "note": auditNote,
	})
}

func runMockAudit(addr string) {
	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, "ok") })
	mux.HandleFunc("/audit", func(w http.ResponseWriter, r *http.Request) {
		fault := r.URL.Query().Get("fault")
		if fault == "timeout" {
			time.Sleep(2 * time.Second)
		}
		if fault == "500" {
			http.Error(w, "mock audit internal error", 500)
			return
		}
		result := "pass"
		if rr := r.URL.Query().Get("result"); rr != "" {
			result = rr
		}
		writeJSON(w, 200, map[string]string{"result": result, "reason": "mock"})
	})
	log.Printf("mock 机审监听 %s", addr)
	log.Fatal(http.ListenAndServe(addr, mux))
}

func waitDB(db *sql.DB) {
	for i := 0; i < 60; i++ {
		if err := db.Ping(); err == nil {
			return
		}
		time.Sleep(500 * time.Millisecond)
	}
	log.Fatal("MySQL 连接超时")
}

func main() {
	role := flag.String("role", "api", "api 或 mockaudit")
	addr := flag.String("addr", env("ADDR", ":8080"), "监听地址")
	flag.Parse()
	if *role == "mockaudit" {
		runMockAudit(*addr)
		return
	}
	dsn := env("MYSQL_DSN", "root@tcp(luban701-mysql:3306)/ch70_1?parseTime=true")
	db, err := sql.Open("mysql", dsn)
	if err != nil {
		log.Fatal(err)
	}
	waitDB(db)
	s := &service{
		db:         db,
		redisAddr:  env("REDIS_ADDR", "luban701-redis:6379"),
		mockURL:    env("MOCKAUDIT_URL", "http://127.0.0.1:9091/audit"),
		secret:     []byte(env("AUDIT_SECRET", "demo-audit-secret")),
		selfURL:    env("SELF_URL", "http://127.0.0.1:8080"),
		mockClient: &http.Client{Timeout: 800 * time.Millisecond},
		selfClient: &http.Client{Timeout: 3 * time.Second},
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, "ok") })
	mux.HandleFunc("/content", s.handleContentCreate)
	mux.HandleFunc("/content/", s.handleContentGet)
	mux.HandleFunc("/callback", s.handleCallback)
	mux.HandleFunc("/admin/switch", s.handleAdminSwitch)
	log.Printf("审核 API 监听 %s，Redis=%s MySQL=%s", *addr, s.redisAddr, dsn)
	log.Fatal(http.ListenAndServe(*addr, mux))
}
