package main

import (
	"bufio"
	"crypto/sha256"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

var dryRun bool

func fail(code int, reason string) {
	if dryRun {
		fmt.Printf("DRY_RUN=1 WOULD_EXIT=%d REASON=%s ACTUAL_EXIT=0\n", code, reason)
		os.Exit(0)
	}
	fmt.Printf("GATE_EXIT=%d REASON=%s\n", code, reason)
	os.Exit(code)
}

func rows(text string) [][]string {
	var out [][]string
	s := bufio.NewScanner(strings.NewReader(text))
	for s.Scan() {
		line := strings.TrimPrefix(strings.TrimSpace(s.Text()), "\ufeff")
		if line == "" || strings.HasPrefix(line, "id\t") || strings.HasPrefix(line, "case\t") {
			continue
		}
		out = append(out, strings.Split(line, "\t"))
	}
	return out
}

func countPrefix(text, prefix string) int {
	n := 0
	for _, line := range strings.Split(text, "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), prefix) {
			n++
		}
	}
	return n
}

func negativeScenarios(text string) int {
	n := 0
	for _, line := range strings.Split(text, "\n") {
		t := strings.TrimSpace(line)
		if strings.HasPrefix(t, "场景：") && strings.Contains(t, "不") {
			n++
		}
	}
	return n
}

func main() {
	storiesFile := flag.String("stories", "stories.tsv", "故事清单 TSV")
	casesFile := flag.String("cases", "cases.tsv", "用例清单 TSV")
	dir := flag.String("dir", ".", "验收特征文件所在目录")
	flag.BoolVar(&dryRun, "dry-run", false, "只告警不卡口")
	flag.Parse()

	sb, err := os.ReadFile(*storiesFile)
	if err != nil {
		fail(5, "READ_ERROR")
	}
	cb, err := os.ReadFile(*casesFile)
	if err != nil {
		fail(5, "READ_ERROR")
	}
	stories, cases := rows(string(sb)), rows(string(cb))
	if len(stories) == 0 || len(cases) == 0 {
		fail(5, "EMPTY_INPUT")
	}
	storySum, caseSum := sha256.Sum256(sb), sha256.Sum256(cb)
	fmt.Printf("STORY_FILE=%s SHA256_12=%x\n", filepath.Base(*storiesFile), storySum[:6])
	fmt.Printf("CASE_FILE=%s SHA256_12=%x\n", filepath.Base(*casesFile), caseSum[:6])

	for _, r := range stories {
		if len(r) < 5 {
			fail(2, "WEAK_STORY_ROW")
		}
		role, value, feature := r[1], r[3], r[4]
		if role == "" || role == "用户" {
			fail(2, "WEAK_ROLE")
		}
		if value == "" {
			fail(2, "WEAK_VALUE")
		}
		body, err := os.ReadFile(filepath.Join(*dir, feature))
		if err != nil {
			fail(3, "AC_MISSING")
		}
		text := string(body)
		given, when, then := countPrefix(text, "假设"), countPrefix(text, "当"), countPrefix(text, "那么")
		if given == 0 || when == 0 || then == 0 {
			fail(3, "AC_NOT_GWT")
		}
		neg := negativeScenarios(text)
		if neg == 0 {
			fail(3, "AC_NO_NEGATIVE")
		}
		fmt.Printf("STORY[%s] ROLE=%s VALUE=%s\n", r[0], role, value)
		fmt.Printf("FEATURE=%s GIVEN=%d WHEN=%d THEN=%d NEGATIVE=%d\n", feature, given, when, then, neg)
	}
	for _, r := range cases {
		if len(r) < 8 {
			fail(4, "CASE_BAD_ROW")
		}
		if r[5] == "0" || r[6] == "0" {
			fail(4, "NO_BRANCH_OWNER")
		}
		fmt.Printf("CASE[%s] MAIN=%s ALT=%s EXC=%s POST=%s\n", r[0], r[4], r[5], r[6], r[7])
	}
	fmt.Printf("STORIES=%d CASES=%d\n", len(stories), len(cases))
	fmt.Println("GATE_EXIT=0 REASON=PASS")
}
