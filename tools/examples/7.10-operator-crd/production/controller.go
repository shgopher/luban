// 最小教学控制器：零第三方依赖，用 kubectl 调 API server，演示调谐回路。
// 真实生产请用 controller-runtime / client-go 的 informer + workqueue；这里刻意用子进程，
// 把「读 spec → 读现状 → 缩小差异 → 写 status」这条回路留在 100 行内。
package main

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"
)

type meta struct {
	Name              string            `json:"name"`
	UID               string            `json:"uid"`
	Generation        int               `json:"generation"`
	DeletionTimestamp string            `json:"deletionTimestamp"`
	Finalizers        []string          `json:"finalizers"`
	Annotations       map[string]string `json:"annotations"`
}
type database struct {
	Metadata meta `json:"metadata"`
	Spec     struct {
		Version   string `json:"version"`
		StorageGB int    `json:"storageGB"`
	} `json:"spec"`
	Status struct {
		Phase              string `json:"phase"`
		ObservedGeneration int    `json:"observedGeneration"`
	} `json:"status"`
}
type dbList struct {
	Items []database `json:"items"`
}

var kubectl, ctx, ns string

func kx(args ...string) (string, error) {
	all := append([]string{"--context", ctx}, args...)
	out, err := exec.Command(kubectl, all...).CombinedOutput()
	return strings.TrimSpace(string(out)), err
}

func applyConfigMap(d database) error {
	yaml := fmt.Sprintf(`apiVersion: v1
kind: ConfigMap
metadata:
  name: %s-config
  namespace: %s
  ownerReferences:
  - apiVersion: example.com/v1
    kind: Database
    name: %s
    uid: %s
    controller: true
    blockOwnerDeletion: true
data:
  version: "%s"
  storageGB: "%d"
`, d.Metadata.Name, ns, d.Metadata.Name, d.Metadata.UID, d.Spec.Version, d.Spec.StorageGB)
	cmd := exec.Command(kubectl, "--context", ctx, "apply", "-f", "-")
	cmd.Stdin = strings.NewReader(yaml)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("%s", strings.TrimSpace(string(out)))
	}
	return nil
}

func patchStatus(name, phase string, gen int) error {
	p := fmt.Sprintf(`{"status":{"phase":%q,"observedGeneration":%d,"conditions":[{"type":"Ready","status":"True","reason":"Reconciled","message":"configmap in sync"}]}}`, phase, gen)
	_, err := kx("patch", "database", name, "-n", ns, "--subresource=status", "--type=merge", "-p", p)
	return err
}

func reconcile(d database, round int) {
	name := d.Metadata.Name
	if d.Metadata.DeletionTimestamp != "" {
		held := d.Metadata.Annotations["luban.io/cleanup"] == "hold"
		hasFinalizer := false
		for _, f := range d.Metadata.Finalizers {
			if f == "luban.io/cleanup" {
				hasFinalizer = true
			}
		}
		if !hasFinalizer {
			return
		}
		if held {
			fmt.Printf("r%02d %s finalizer HOLD：清理未成功，保留 finalizer，失败写进 status\n", round, name)
			_ = patchStatus(name, "Terminating", d.Metadata.Generation)
			return
		}
		_, err := kx("patch", "database", name, "-n", ns, "--type=merge", `-p`, `{"metadata":{"finalizers":[]}}`)
		fmt.Printf("r%02d %s finalizer REMOVE err=%v\n", round, name, err)
		return
	}
	if d.Status.Phase == "Ready" && d.Status.ObservedGeneration == d.Metadata.Generation {
		if _, err := kx("get", "cm", name+"-config", "-n", ns); err == nil {
			fmt.Printf("r%02d %s steady gen=%d\n", round, name, d.Metadata.Generation)
			return
		}
	}
	if err := applyConfigMap(d); err != nil {
		fmt.Printf("r%02d %s apply cm FAILED: %s\n", round, name, err)
		return
	}
	if err := patchStatus(name, "Ready", d.Metadata.Generation); err != nil {
		fmt.Printf("r%02d %s patch status FAILED: %s\n", round, name, err)
		return
	}
	fmt.Printf("r%02d %s reconcile gen=%d cm=%s/%d status=Ready\n", round, name, d.Metadata.Generation, d.Spec.Version, d.Spec.StorageGB)
}

func main() {
	kubectl = os.Getenv("KUBECTL_BIN")
	if kubectl == "" {
		kubectl = "kubectl"
	}
	ctx = os.Getenv("KUBE_CONTEXT")
	ns = os.Getenv("L710_NS")
	if ns == "" {
		ns = "l710-op"
	}
	rounds := 90
	for r := 1; r <= rounds; r++ {
		out, err := kx("get", "databases", "-n", ns, "-o", "json")
		if err != nil {
			fmt.Printf("r%02d list FAILED: %s\n", r, out)
			time.Sleep(time.Second)
			continue
		}
		var list dbList
		if err := json.Unmarshal([]byte(out), &list); err != nil {
			fmt.Printf("r%02d decode FAILED: %v\n", r, err)
			time.Sleep(time.Second)
			continue
		}
		for _, d := range list.Items {
			reconcile(d, r)
		}
		time.Sleep(time.Second)
	}
}
