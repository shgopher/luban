// 生产版：目录与库存是两个独立进程，各自有自己的 Product 类型。
// 库存只通过 HTTP 拿到目录的 DTO，并在「防腐层」里翻译成本地模型。
// 跑法见 README；纯标准库，不依赖任何中间件。
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"time"
)

var (
	mode     = flag.String("mode", "catalog", "catalog | inventory | call | snapshot")
	port     = flag.Int("port", 38091, "本进程监听端口")
	catalog  = flag.String("catalog", "http://127.0.0.1:38091", "目录服务地址")
	target   = flag.String("target", "http://127.0.0.1:38092/available?id=p1", "call 模式请求地址")
	fallback = flag.Bool("fallback", false, "库存服务在目录不可达时用本地快照")
	renamed  = false // catalog 是否把 sale_price 改名为 price：模拟契约漂移
	price    = 29900
)

// catalogProduct 是目录上下文里的 Product：展示用，有标题、主图和上架状态。
type catalogProduct struct {
	ID        string   `json:"id"`
	Title     string   `json:"title"`
	ImageURLs []string `json:"image_urls"`
	SalePrice int      `json:"sale_price"`
	Status    string   `json:"status"`
}

// inventoryProduct 是库存上下文里的 Product：只有可承诺的实物数量。
type inventoryProduct struct {
	ID     string
	OnHand int
	Locked int
}

// translate 就是防腐层：目录的 DTO 只在这一处被翻译，库存模型不认识目录字段。
// 目录把 sale_price 改名后，这里会明确报错，而不是把零当成价格继续算。
func translate(body []byte) (inventoryProduct, error) {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(body, &raw); err != nil {
		return inventoryProduct{}, fmt.Errorf("decode catalog dto: %w", err)
	}
	if _, ok := raw["sale_price"]; !ok {
		return inventoryProduct{}, fmt.Errorf("translate: missing sale_price (catalog field renamed)")
	}
	var id string
	_ = json.Unmarshal(raw["id"], &id)
	return inventoryProduct{ID: id, OnHand: 12, Locked: 4}, nil
}

func fetchCatalog() ([]byte, error) {
	client := &http.Client{Timeout: time.Second}
	resp, err := client.Get(*catalog + "/product?id=p1")
	if err != nil {
		return nil, fmt.Errorf("catalog unavailable: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("catalog status %d", resp.StatusCode)
	}
	return io.ReadAll(resp.Body)
}

func catalogHandler(w http.ResponseWriter, r *http.Request) {
	switch r.URL.Path {
	case "/product":
		p := catalogProduct{ID: "p1", Title: "保温杯", ImageURLs: []string{"/p1.jpg"}, SalePrice: price, Status: "on"}
		if renamed {
			// 契约漂移：字段名从 sale_price 变成 price，但值没变。
			fmt.Fprintf(w, `{"id":"p1","title":"保温杯","price":%d,"status":"on"}`, price)
			return
		}
		_ = json.NewEncoder(w).Encode(p)
	case "/admin/rename":
		renamed = r.URL.Query().Get("on") == "1"
		fmt.Fprintf(w, "sale_price renamed=%v\n", renamed)
	case "/admin/price":
		fmt.Sscanf(r.URL.Query().Get("value"), "%d", &price)
		fmt.Fprintf(w, "catalog price=%d\n", price)
	default:
		http.NotFound(w, r)
	}
}

func inventoryHandler(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/available" {
		http.NotFound(w, r)
		return
	}
	body, err := fetchCatalog()
	if err != nil {
		if *fallback {
			fmt.Fprintf(w, "id=p1 available=8 source=local_snapshot reason=%v\n", err)
			return
		}
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	p, err := translate(body)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	fmt.Fprintf(w, "id=%s available=%d source=catalog_dto\n", p.ID, p.OnHand-p.Locked)
}

func call(url string) {
	client := &http.Client{Timeout: time.Second}
	resp, err := client.Get(url)
	if err != nil {
		fmt.Printf("ERR  %v\n", err)
		os.Exit(2)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	fmt.Printf("HTTP %d  %s", resp.StatusCode, b)
	if resp.StatusCode != http.StatusOK {
		os.Exit(2)
	}
}

// admin 让目录服务改配置，演示「下单之后目录改价」。
func admin(url string) {
	client := &http.Client{Timeout: time.Second}
	resp, err := client.Get(url)
	if err != nil {
		fmt.Println(err)
		os.Exit(2)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	fmt.Printf("admin: %s", b)
}

// snapshot 演示交易快照：下单那一刻记下价格，之后目录改价不影响已记下的值。
func snapshot() {
	b, err := fetchCatalog()
	if err != nil {
		fmt.Println(err)
		os.Exit(2)
	}
	p, err := translate(b)
	if err != nil {
		fmt.Println(err)
		os.Exit(2)
	}
	snapPrice := price
	fmt.Printf("trade snapshot: id=%s price_cents=%d qty=%d\n", p.ID, snapPrice, 2)
	admin(*catalog + "/admin/price?value=39900")
	b2, _ := fetchCatalog()
	var fresh map[string]any
	_ = json.Unmarshal(b2, &fresh)
	fmt.Printf("current catalog: price_cents=%v\n", fresh["sale_price"])
	fmt.Printf("trade snapshot still: price_cents=%d  (unchanged)\n", snapPrice)
}

func main() {
	flag.Parse()
	switch *mode {
	case "catalog":
		fmt.Printf("catalog listening :%d\n", *port)
		http.HandleFunc("/", catalogHandler)
		if err := http.ListenAndServe(fmt.Sprintf("127.0.0.1:%d", *port), nil); err != nil {
			fmt.Println(err)
			os.Exit(2)
		}
	case "inventory":
		fmt.Printf("inventory listening :%d fallback=%v\n", *port, *fallback)
		http.HandleFunc("/", inventoryHandler)
		if err := http.ListenAndServe(fmt.Sprintf("127.0.0.1:%d", *port), nil); err != nil {
			fmt.Println(err)
			os.Exit(2)
		}
	case "call":
		call(*target)
	case "snapshot":
		snapshot()
	default:
		fmt.Println("unknown mode")
		os.Exit(2)
	}
}
