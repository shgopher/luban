// 7.0 的原理版：不用 kubectl，直连 apiserver 开一条 watch 长连接，
// 实时打印 Pod 的 ADDED / MODIFIED / DELETED —— 这就是 Deployment「知道」该补几个 Pod 的方式。
package main

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"flag"
	"fmt"
	"net/http"
	"os"
	"time"
)

// watch 流里每行一个这样的对象；object 只取用得上的几个字段
type event struct {
	Type   string `json:"type"`
	Object struct {
		Metadata struct {
			Name              string `json:"name"`
			CreationTimestamp string `json:"creationTimestamp"`
		} `json:"metadata"`
		Spec struct {
			NodeName string `json:"nodeName"`
		} `json:"spec"`
		Status struct {
			Phase     string `json:"phase"`
			StartTime string `json:"startTime"`
		} `json:"status"`
	} `json:"object"`
}

func main() {
	server := flag.String("server", "", "apiserver 地址，如 https://127.0.0.1:62668")
	ca := flag.String("ca", "ca.crt", "集群 CA 证书")
	cert := flag.String("cert", "client.crt", "客户端证书")
	key := flag.String("key", "client.key", "客户端私钥")
	ns := flag.String("ns", "demo", "看哪个 namespace")
	seconds := flag.Int("seconds", 40, "watch 多久后退出")
	flag.Parse()
	if *server == "" {
		fmt.Println("缺 -server：用 kubectl config view --minify -o jsonpath='{.clusters[0].cluster.server}' 拿")
		os.Exit(2)
	}

	// 三样东西凑出「我就是 kubeconfig 里那个用户」：CA 用来验服务端，cert/key 用来证明客户端身份
	pool := x509.NewCertPool()
	caBytes, err := os.ReadFile(*ca)
	if err != nil {
		panic(err)
	}
	pool.AppendCertsFromPEM(caBytes)
	pair, err := tls.LoadX509KeyPair(*cert, *key)
	if err != nil {
		panic(err)
	}
	hc := &http.Client{Transport: &http.Transport{
		TLSClientConfig: &tls.Config{RootCAs: pool, Certificates: []tls.Certificate{pair}},
	}}

	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(*seconds)*time.Second)
	defer cancel()

	// watch=1 表示「别返回一次就断，挂着，有变化就推一行」；resourceVersion=0 从当前最新开始
	url := fmt.Sprintf("%s/api/v1/namespaces/%s/pods?watch=1&resourceVersion=0", *server, *ns)
	req, _ := http.NewRequestWithContext(ctx, "GET", url, nil)
	resp, err := hc.Do(req)
	if err != nil {
		panic(err)
	}
	defer resp.Body.Close()
	fmt.Printf("GET %s\n→ %s（连上了就会挂着，不再返回）\n\n", url, resp.Status)

	dec := json.NewDecoder(resp.Body)
	for {
		var ev event
		if err := dec.Decode(&ev); err != nil {
			return // 超时或被服务端断开
		}
		fmt.Printf("%s  %-9s %-28s phase=%-8s node=%s\n",
			time.Now().Format("15:04:05.000"), ev.Type, ev.Object.Metadata.Name,
			ev.Object.Status.Phase, ev.Object.Spec.NodeName)
	}
}
