// 生产版：把审计日志做成会拦人的门禁 + 证据封存工具。
// 只读/只写本地 NDJSON 文件，标准库实现；退出码即判定结果，便于接 CI 或定时巡检。
package main

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"strings"
)

const genesis = "0000000000000000"

type Event struct {
	Seq    int    `json:"seq"`
	Time   string `json:"time"`
	Actor  string `json:"actor"`
	Action string `json:"action"`
	Target string `json:"target"`
	Result string `json:"result"`
	Prev   string `json:"prev_hash"`
	Hash   string `json:"hash"`
}

func digest(e Event) string {
	line := fmt.Sprintf("%d|%s|%s|%s|%s|%s|%s", e.Seq, e.Time, e.Actor, e.Action, e.Target, e.Result, e.Prev)
	sum := sha256.Sum256([]byte(line))
	return hex.EncodeToString(sum[:])
}

func seedRows() []Event {
	rows := []Event{
		{1, "2026-12-10T09:00:00Z", "alice", "login", "web-console", "success", "", ""},
		{2, "2026-12-10T09:05:00Z", "bob", "export", "user-table:100000", "success", "", ""},
		{3, "2026-12-10T09:07:00Z", "carol", "delete", "order:42", "denied", "", ""},
		{4, "2026-12-10T09:11:00Z", "dave", "grant", "role:admin", "success", "", ""},
	}
	prev := genesis
	for i := range rows {
		rows[i].Prev = prev
		rows[i].Hash = digest(rows[i])
		prev = rows[i].Hash
	}
	return rows
}

func writeRows(path string, rows []Event) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	w := bufio.NewWriter(f)
	for _, e := range rows {
		b, _ := json.Marshal(e)
		if _, err := fmt.Fprintln(w, string(b)); err != nil {
			return err
		}
	}
	return w.Flush()
}

func readRows(path string) ([]Event, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var rows []Event
	s := bufio.NewScanner(f)
	for s.Scan() {
		line := strings.TrimSpace(s.Text())
		if line == "" {
			continue
		}
		var e Event
		if err := json.Unmarshal([]byte(line), &e); err != nil {
			return nil, fmt.Errorf("line %d bad json: %w", len(rows)+1, err)
		}
		rows = append(rows, e)
	}
	return rows, s.Err()
}

// check 先查五要素齐不齐，再查哈希链；返回 (摘要, 退出码)。
func check(rows []Event) (string, int) {
	for _, e := range rows {
		missing := []string{}
		if e.Actor == "" {
			missing = append(missing, "Who/actor")
		}
		if e.Time == "" {
			missing = append(missing, "When/time")
		}
		if e.Target == "" || e.Action == "" {
			missing = append(missing, "What/Action")
		}
		if e.Result == "" {
			missing = append(missing, "Result")
		}
		if len(missing) > 0 {
			return fmt.Sprintf("VERIFY FAIL: seq %d missing %s", e.Seq, strings.Join(missing, ",")), 3
		}
	}
	prev := genesis
	for _, e := range rows {
		if e.Prev != prev {
			return fmt.Sprintf("VERIFY FAIL: seq %d prev mismatch got=%s want=%s", e.Seq, e.Prev[:8], prev[:8]), 2
		}
		if digest(e) != e.Hash {
			return fmt.Sprintf("VERIFY FAIL: seq %d hash mismatch", e.Seq), 2
		}
		prev = e.Hash
	}
	return fmt.Sprintf("VERIFY OK: %d events, 5 fields each, chain intact", len(rows)), 0
}

func fail(msg string, code int) {
	fmt.Println(msg)
	os.Exit(code)
}

func main() {
	mode := flag.String("mode", "verify", "seed|verify|seal|tamper|drop|blank")
	log := flag.String("log", "audit.ndjson", "审计日志文件")
	dry := flag.Bool("dry-run", false, "seal 时只打印清单不落盘")
	flag.Parse()

	rows, err := readRows(*log)
	if *mode == "seed" {
		if err := writeRows(*log, seedRows()); err != nil {
			fail("SEED FAIL: "+err.Error(), 5)
		}
		fmt.Println("seeded 4 events -> " + *log)
		return
	}
	if err != nil {
		fail("VERIFY FAIL: "+err.Error(), 4)
	}

	switch *mode {
	case "tamper":
		if len(rows) < 2 {
			fail("TAMPER FAIL: need >=2 events", 5)
		}
		rows[1].Result = "denied" // 改字段，故意不重算 Hash / 不改下游 Prev
		if err := writeRows(*log, rows); err != nil {
			fail("TAMPER FAIL: " + err.Error(), 5)
		}
		fmt.Println("tampered seq=2 result success->denied (hash left unchanged)")
	case "drop":
		if len(rows) < 4 {
			fail("DROP FAIL: need >=4 events", 5)
		}
		rows = append(rows[:2], rows[3:]...)
		if err := writeRows(*log, rows); err != nil {
			fail("DROP FAIL: " + err.Error(), 5)
		}
		fmt.Println("dropped seq=3")
	case "blank":
		if len(rows) < 1 {
			fail("BLANK FAIL: empty log", 5)
		}
		rows[0].Actor = ""
		if err := writeRows(*log, rows); err != nil {
			fail("BLANK FAIL: " + err.Error(), 5)
		}
		fmt.Println("blanked seq=1 actor")
	case "verify":
		msg, code := check(rows)
		fmt.Println(msg)
		os.Exit(code)
	case "seal":
		msg, code := check(rows)
		if code != 0 {
			fail(msg, code)
		}
		b, err := os.ReadFile(*log)
		if err != nil {
			fail("SEAL FAIL: " + err.Error(), 5)
		}
		sum := sha256.Sum256(b)
		manifest := fmt.Sprintf("manifest for %s\nsha256=%s\nevents=%d\nwindow=%s..%s\n",
			*log, hex.EncodeToString(sum[:]), len(rows), rows[0].Time, rows[len(rows)-1].Time)
		if *dry {
			fmt.Print("DRY-RUN: would write " + *log + ".sha256\n" + manifest)
			return
		}
		if err := os.WriteFile(*log+".sha256", []byte(manifest), 0644); err != nil {
			fail("SEAL FAIL: " + err.Error(), 5)
		}
		fmt.Print("SEALED: " + *log + ".sha256\n" + manifest)
	default:
		fail("unknown mode: "+*mode, 5)
	}
}
