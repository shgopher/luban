// 生产版：读一份钉死版本的策略文件 + 一张数据流清单，给每条流判路径、查证据、拦拆分。
// 退出码：0 全通过；1 有违规；2 用法错；3 策略指纹不符；4 清单格式错。
package main

import (
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"sort"
	"strconv"
	"strings"
)

type policy struct {
	Version       string `json:"version"`
	Effective     string `json:"effective"`
	ExemptLT      int    `json:"exempt_lt"`
	AssessPI      int    `json:"assess_pi_gte"`
	AssessSens    int    `json:"assess_sensitive_gte"`
	ContractPI    int    `json:"contract_pi_gte"`
	SourceEvaluation string `json:"source_evaluation"`
	SourceCert    string `json:"source_certification"`
}

type flow struct {
	id, from, to, country, declared, safeguards, evidence string
	ciio, important                                       bool
	pi, sensitive                                         int
}

type result struct {
	ID       string `json:"id"`
	Route    string `json:"route"`
	Declared string `json:"declared"`
	Status   string `json:"status"`
}

func mustInt(s string, code int) int {
	n, err := strconv.Atoi(strings.TrimSpace(s))
	if err != nil {
		fmt.Printf("MALFORMED number=%q exit=%d\n", s, code)
		os.Exit(code)
	}
	return n
}

func route(p policy, ciio, important bool, pi, sens int) string {
	if ciio || important || pi >= p.AssessPI || sens >= p.AssessSens {
		return "ASSESSMENT"
	}
	if pi >= p.ContractPI || sens > 0 {
		return "CONTRACT_OR_CERT"
	}
	if pi > 0 {
		return "EXEMPT"
	}
	return "NO_PI"
}

func allowed(declared, route string) bool {
	switch strings.TrimSpace(declared) {
	case "安全评估":
		return route == "ASSESSMENT"
	case "标准合同", "认证":
		return route == "CONTRACT_OR_CERT"
	case "豁免", "不涉及个人信息":
		return route == "EXEMPT" || route == "NO_PI"
	}
	return false
}

func main() {
	policyPath := flag.String("policy", "policy.json", "策略文件路径")
	expectSHA := flag.String("policy-sha", "", "策略文件 sha256 锁")
	flowsPath := flag.String("flows", "flows.csv", "数据流清单 CSV")
	outPath := flag.String("out", "evidence.json", "证据输出文件")
	dryrun := flag.Bool("dryrun", false, "只打印、不落盘")
	flag.Parse()

	raw, err := os.ReadFile(*policyPath)
	if err != nil {
		fmt.Printf("POLICY_MISSING path=%s exit=3\n", *policyPath)
		os.Exit(3)
	}
	sum := sha256.Sum256(raw)
	gotSHA := hex.EncodeToString(sum[:])
	if *expectSHA != "" && gotSHA != *expectSHA {
		fmt.Printf("POLICY_SHA_MISMATCH got=%s want=%s exit=3\n", gotSHA, *expectSHA)
		os.Exit(3)
	}
	var p policy
	if err := json.Unmarshal(raw, &p); err != nil {
		fmt.Printf("POLICY_MALFORMED exit=4\n")
		os.Exit(4)
	}

	f, err := os.Open(*flowsPath)
	if err != nil {
		fmt.Printf("FLOWS_MISSING path=%s exit=4\n", *flowsPath)
		os.Exit(4)
	}
	defer f.Close()
	rows, err := csv.NewReader(f).ReadAll()
	if err != nil || len(rows) < 2 {
		fmt.Printf("FLOWS_MALFORMED exit=4\n")
		os.Exit(4)
	}

	var flows []flow
	for _, r := range rows[1:] {
		if len(r) != 11 {
			fmt.Printf("FLOWS_COLUMNS want=11 got=%d exit=4\n", len(r))
			os.Exit(4)
		}
		flows = append(flows, flow{
			id: r[0], from: r[1], to: r[2], country: r[3],
			ciio: r[4] == "true", important: r[5] == "true",
			pi: mustInt(r[6], 4), sensitive: mustInt(r[7], 4),
			declared: r[8], safeguards: r[9], evidence: r[10],
		})
	}

	results := make([]result, 0, len(flows))
	var issues []string
	groups := map[string]*struct{ n, pi, sens int }{}
	for _, fl := range flows {
		r := route(p, fl.ciio, fl.important, fl.pi, fl.sensitive)
		status := "OK"
		reasons := []string{}
		if !allowed(fl.declared, r) {
			reasons = append(reasons, fmt.Sprintf("path_mismatch want=%s got=%s", r, fl.declared))
		}
		if fl.pi > 0 || fl.sensitive > 0 {
			if strings.TrimSpace(fl.safeguards) == "" {
				reasons = append(reasons, "missing_safeguards")
			}
			if strings.TrimSpace(fl.evidence) == "" {
				reasons = append(reasons, "missing_evidence")
			}
		}
		if len(reasons) > 0 {
			status = "BLOCK"
			issues = append(issues, fl.id+" "+strings.Join(reasons, " "))
		}
		results = append(results, result{ID: fl.id, Route: r, Declared: fl.declared, Status: status})
		key := fl.to + "/" + fl.country
		if groups[key] == nil {
			groups[key] = &struct{ n, pi, sens int }{}
		}
		groups[key].n++
		groups[key].pi += fl.pi
		groups[key].sens += fl.sensitive
	}

	// 同一接收方拆多批：单批都不到评估线、合计却越过评估线，按认证办法第 5 条禁止拆分。
	keys := make([]string, 0, len(groups))
	for k := range groups {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		g := groups[k]
		if g.n > 1 && (g.pi >= p.AssessPI || g.sens >= p.AssessSens) {
			issues = append(issues, fmt.Sprintf("%s split_evasion n=%d sum_pi=%d sum_sensitive=%d", k, g.n, g.pi, g.sens))
		}
	}

	for _, r := range results {
		prefix := ""
		if *dryrun {
			prefix = "[DRYRUN] "
		}
		fmt.Printf("%s%s route=%s declared=%s status=%s\n", prefix, r.ID, r.Route, r.Declared, r.Status)
	}
	for _, issue := range issues {
		fmt.Printf("ISSUE %s\n", issue)
	}
	code := 0
	if len(issues) > 0 {
		code = 1
	}
	fmt.Printf("SUMMARY policy=%s sha256=%s flows=%d issues=%d exit=%d\n", p.Version, gotSHA, len(flows), len(issues), code)

	if !*dryrun {
		payload := map[string]interface{}{
			"policy_version": p.Version, "policy_sha256": gotSHA,
			"flows": results, "issues": issues,
		}
		b, _ := json.MarshalIndent(payload, "", "  ")
		if err := os.WriteFile(*outPath, append(b, '\n'), 0644); err != nil {
			fmt.Printf("WRITE_FAILED path=%s exit=4\n", *outPath)
			os.Exit(4)
		}
		fmt.Printf("EVIDENCE %s\n", *outPath)
	} else {
		fmt.Println("EVIDENCE skipped (dryrun)")
	}
	os.Exit(code)
}
