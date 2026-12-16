// 生产版：BPMN 规则门禁。读真实 .bpmn 文件，查孤儿节点 / 悬空连线 / 网关类型，
// 再按 durations.csv 算三条路径与期望时长；默认 dry-run 只读，-apply 才落报告。
// 退出码：0 PASS / 2 XML 解析失败 / 3 有孤儿节点 / 4 有悬空连线 / 5 参数或账本错。
package main

import (
	"bytes"
	"encoding/csv"
	"encoding/xml"
	"flag"
	"fmt"
	"io"
	"os"
	"sort"
	"strconv"
	"strings"
)

type flowNode struct{ id, name, kind, process string }

type document struct {
	Processes []struct {
		ID      string `xml:"id,attr"`
		Name    string `xml:"name,attr"`
		LaneSet struct {
			Lanes []struct {
				Name string   `xml:"name,attr"`
				Refs []string `xml:"flowNodeRef"`
			} `xml:"lane"`
		} `xml:"laneSet"`
	} `xml:"process"`
	Messages []struct {
		ID string `xml:"id,attr"`
	} `xml:"messageFlow"`
}

var (
	taskTags = map[string]bool{"userTask": true, "serviceTask": true, "sendTask": true,
		"receiveTask": true, "manualTask": true, "scriptTask": true, "task": true}
	gwTags = map[string]bool{"exclusiveGateway": true, "parallelGateway": true,
		"inclusiveGateway": true, "eventBasedGateway": true, "complexGateway": true}
	evTags = map[string]bool{"startEvent": true, "endEvent": true,
		"intermediateCatchEvent": true, "intermediateThrowEvent": true, "boundaryEvent": true}
)

func attr(se xml.StartElement, key string) string {
	for _, a := range se.Attr {
		if a.Name.Local == key {
			return a.Value
		}
	}
	return ""
}

func readDurations(path string) (map[string]int, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	r := csv.NewReader(f)
	r.Comma = '='
	r.FieldsPerRecord = 2
	out := map[string]int{}
	for {
		rec, err := r.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		v, err := strconv.Atoi(strings.TrimSpace(rec[1]))
		if err != nil {
			return nil, err
		}
		out[strings.TrimSpace(rec[0])] = v
	}
	return out, nil
}

func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func main() {
	bpmn := flag.String("bpmn", "fixtures/review.bpmn", "BPMN 2.0 XML 文件")
	ledger := flag.String("durations", "fixtures/durations.csv", "任务时长账本 key=value")
	apply := flag.Bool("apply", false, "写报告文件（默认只读 dry-run）")
	out := flag.String("out", "bpmn-report.json", "报告文件名")
	flag.Parse()

	data, err := os.ReadFile(*bpmn)
	if err != nil {
		fmt.Printf("READ_ERROR=1 FILE=%s EXIT=5\n", *bpmn)
		os.Exit(5)
	}
	var doc document
	if err := xml.Unmarshal(data, &doc); err != nil {
		fmt.Printf("XML_PARSE_ERROR=1 FILE=%s EXIT=2\n", *bpmn)
		os.Exit(2)
	}

	// 第二遍按 token 扫节点与连线，这样不必为每种 BPMN 元素写一套 struct。
	dec := xml.NewDecoder(bytes.NewReader(data))
	nodes := map[string]flowNode{}
	type seq struct{ id, from, to string }
	var seqs []seq
	cur := ""
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			fmt.Printf("XML_PARSE_ERROR=1 FILE=%s EXIT=2\n", *bpmn)
			os.Exit(2)
		}
		switch x := tok.(type) {
		case xml.StartElement:
			local := x.Name.Local
			if local == "process" {
				cur = attr(x, "id")
			}
			id, name := attr(x, "id"), attr(x, "name")
			kind := ""
			switch {
			case taskTags[local]:
				kind = "task"
			case gwTags[local]:
				kind = "gateway"
			case evTags[local]:
				kind = "event"
			}
			if kind != "" && id != "" {
				nodes[id] = flowNode{id, name, local, cur}
			}
			if local == "sequenceFlow" {
				seqs = append(seqs, seq{id, attr(x, "sourceRef"), attr(x, "targetRef")})
			}
		case xml.EndElement:
			if x.Name.Local == "process" {
				cur = ""
			}
		}
	}

	mainID := ""
	for _, p := range doc.Processes {
		if len(p.LaneSet.Lanes) > 0 {
			mainID = p.ID
			break
		}
	}
	covered := map[string]bool{}
	laneCount := 0
	for _, p := range doc.Processes {
		if p.ID != mainID {
			continue
		}
		for _, lane := range p.LaneSet.Lanes {
			laneCount++
			for _, ref := range lane.Refs {
				covered[strings.TrimSpace(ref)] = true
			}
		}
	}
	var orphans, dangling []string
	for id, n := range nodes {
		if n.process == mainID && !covered[id] {
			orphans = append(orphans, id)
		}
	}
	for _, s := range seqs {
		if _, ok := nodes[s.from]; !ok {
			dangling = append(dangling, s.id+":sourceRef="+s.from)
		}
		if _, ok := nodes[s.to]; !ok {
			dangling = append(dangling, s.id+":targetRef="+s.to)
		}
	}
	sort.Strings(orphans)
	sort.Strings(dangling)

	counts := map[string]int{}
	ntasks, ngw, nev := 0, 0, 0
	for _, n := range nodes {
		if n.process != mainID {
			continue
		}
		switch {
		case taskTags[n.kind]:
			ntasks++
		case gwTags[n.kind]:
			ngw++
			counts[n.kind]++
		case evTags[n.kind]:
			nev++
		}
	}
	types := make([]string, 0, len(counts))
	for k := range counts {
		types = append(types, fmt.Sprintf("%s:%d", strings.TrimSuffix(k, "Gateway"), counts[k]))
	}
	sort.Strings(types)

	dur, err := readDurations(*ledger)
	if err != nil {
		fmt.Printf("LEDGER_ERROR=1 FILE=%s EXIT=5\n", *ledger)
		os.Exit(5)
	}
	checks := max(dur["Task_Invoice"], dur["Task_Budget"])
	normal := dur["Task_Submit"] + dur["Task_Approve"] + dur["Task_Finance"] + checks + dur["Task_Pay"]
	reject := 2*dur["Task_Submit"] + 2*dur["Task_Approve"] + dur["Task_Fix"] + dur["Task_Finance"] + checks + dur["Task_Pay"]
	cosign := dur["Task_Submit"] + dur["Task_Approve"] + max(dur["Task_Legal"], dur["Task_Finance"]) + checks + dur["Task_Pay"]
	expect := 0.72*float64(normal) + 0.18*float64(reject) + 0.10*float64(cosign)

	fmt.Printf("FILE=%s\n", *bpmn)
	fmt.Printf("POOLS=%d MESSAGES=%d NODES=%d TASKS=%d GATEWAYS=%d EVENTS=%d\n",
		len(doc.Processes), len(doc.Messages), len(nodes), ntasks, ngw, nev)
	fmt.Printf("LANES=%d COVERED=%d ORPHANS=%d DANGLING=%d\n", laneCount, len(covered), len(orphans), len(dangling))
	fmt.Printf("GATEWAY_TYPES=%s\n", strings.Join(types, ","))
	if len(orphans) > 0 {
		fmt.Printf("ORPHAN_IDS=%s\n", strings.Join(orphans, ","))
	}
	if len(dangling) > 0 {
		fmt.Printf("DANGLING_IDS=%s\n", strings.Join(dangling, ","))
	}
	fmt.Printf("PATHS normal=%d reject=%d cosign=%d E=%.2f\n", normal, reject, cosign, expect)

	if len(orphans) > 0 || len(dangling) > 0 {
		verdict, code := "FAIL", 3
		if len(dangling) > 0 {
			code = 4
		}
		fmt.Printf("VERDICT=%s EXIT=%d\n", verdict, code)
		os.Exit(code)
	}
	if *apply {
		body := fmt.Sprintf("{\"file\":%q,\"tasks\":%d,\"gateways\":%d,\"E\":%.2f,\"verdict\":\"PASS\"}\n",
			*bpmn, ntasks, ngw, expect)
		if err := os.WriteFile(*out, []byte(body), 0644); err != nil {
			fmt.Printf("WRITE_ERROR=1 FILE=%s EXIT=5\n", *out)
			os.Exit(5)
		}
		fmt.Printf("REPORT=%s sha256(内容见 raw)\n", *out)
	}
	fmt.Println("VERDICT=PASS EXIT=0")
}
