package main

import "fmt"

type MinerSet struct { // ① types：用户写 Spec，控制器写 Status
	Name        string
	Replicas    int
	DisplayName string
	Ready       int
	Generation  int
	Observed    int
	Protected   bool
}

func deepcopy(in *MinerSet) *MinerSet { c := *in; return &c } // ② 生成：真项目里由 code-generator 产出

func admit(op string, obj *MinerSet) error { // ③ 准入：写 etcd 之前改字段或拒绝
	if op == "DELETE" && obj.Protected {
		return fmt.Errorf("deletion protection is on")
	}
	if op == "CREATE" && obj.DisplayName == "" {
		obj.DisplayName = "miner-for-" + obj.Name
	}
	return nil
}

func route(path string) string { // ④ 注册：一个路径一个 handler
	switch path {
	case "/apis/apps.luban716.dev/v1/minersets":
		return "POST /minersets -> 201"
	case "/apis/apps.luban716.dev/v1/minersets/status":
		return "PATCH /minersets/status -> 200"
	}
	return "404"
}

func reconcile(obj *MinerSet) { // ⑤ 控制器：让 status 追平 spec
	if obj.Observed != obj.Generation {
		obj.Ready, obj.Observed = obj.Replicas, obj.Generation
	}
}

func clean(db map[string]bool, name string) { delete(db, name) } // ⑥ 对账：清另一份存储里的残留

func main() {
	db := map[string]bool{"ms-1": true} // 假装是 K8s 之外的 DB 表
	obj := &MinerSet{Name: "ms-1", Replicas: 3, Generation: 1, Protected: true}

	_ = admit("CREATE", obj)
	fmt.Println(route("/apis/apps.luban716.dev/v1/minersets"))
	fmt.Printf("admit: displayName=%s\n", obj.DisplayName)
	fmt.Printf("before reconcile: gen=%d observed=%d ready=%d\n", obj.Generation, obj.Observed, obj.Ready)

	reconcile(obj)
	fmt.Println(route("/apis/apps.luban716.dev/v1/minersets/status"))
	fmt.Printf("after reconcile: gen=%d observed=%d ready=%d\n", obj.Generation, obj.Observed, obj.Ready)

	snapshot := deepcopy(obj) // 改副本不会改缓存里的原对象
	snapshot.Ready = 0
	fmt.Printf("deepcopy: original ready=%d copy ready=%d\n", obj.Ready, snapshot.Ready)

	fmt.Printf("cleaner before: db[ms-1]=%t\n", db["ms-1"])
	clean(db, "ms-1")
	fmt.Printf("cleaner after: db[ms-1]=%t\n", db["ms-1"])
	fmt.Printf("admit DELETE protected: %v\n", admit("DELETE", obj))
	obj.Protected = false
	fmt.Printf("admit DELETE released: %v\n", admit("DELETE", obj))
}
