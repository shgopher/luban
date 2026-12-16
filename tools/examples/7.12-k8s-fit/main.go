package main

import "fmt"

type Input struct {
	Services    int  // 业务服务个数
	Releases    int  // 每周发布次数
	PlatformEng int  // 专职平台工程师人数
	Isolation   bool // 是否需要强隔离（合规 / 多租户）
}

func main() {
	cases := []Input{
		{Services: 3, Releases: 1, PlatformEng: 0, Isolation: false},
		{Services: 12, Releases: 10, PlatformEng: 1, Isolation: false},
		{Services: 24, Releases: 12, PlatformEng: 3, Isolation: true},
	}

	for i, in := range cases {
		score := 0
		if in.Services >= 10 {
			score += 2
		}
		if in.Releases >= 5 {
			score += 2
		}
		if in.PlatformEng >= 2 {
			score += 2
		}
		if in.Isolation {
			score += 2
		}

		advice := "别上 K8s：单机 + 容器运行时，或托管容器服务"
		if score >= 6 {
			advice = "用 K8s（优先托管控制面）"
		} else if score >= 4 {
			advice = "先上托管容器服务，规模到了再迁 K8s"
		}
		fmt.Printf("场景%d：服务=%d 发布/周=%d 平台工程师=%d 强隔离=%v → 分数=%d，%s\n",
			i+1, in.Services, in.Releases, in.PlatformEng, in.Isolation, score, advice)
	}
}
