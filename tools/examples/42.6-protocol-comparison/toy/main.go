// 原理版：同一个 CreateOrder 请求，四种写法在线上各占多少字节。
// 不装任何中间件、不起任何服务：只用标准库 + 官方 HPACK 编码器 + protobuf 编码器，
// 把「一个请求变成字节」这件事单独拎出来数一遍。
package main

import (
	"bytes"
	"fmt"
	"strconv"

	"golang.org/x/net/http2/hpack"
	"google.golang.org/protobuf/proto"

	orderv1 "demo/gen"
)

type header struct{ name, value string }

// 四种写法共用的那部分头：认证、追踪、UA，业务上真实存在，不是凑数。
var common = []header{
	{"authorization", "Bearer eyJhbGciOiJIUzI1NiJ9.eyJzdWIiOiJ1LTEifQ.sig"},
	{"x-request-id", "7f3a2c1e-9b4d-4c8a"},
	{"user-agent", "order-cli/1.0"},
}

func textRequestBytes(path, body string) (total, line, head, blank, bdy int) {
	line = len("POST " + path + " HTTP/1.1\r\n")
	head = len("host: 127.0.0.1:18081\r\n") + len("content-type: application/json\r\n") + len("content-length: "+strconv.Itoa(len(body))+"\r\n")
	for _, h := range common {
		head += len(h.name + ": " + h.value + "\r\n")
	}
	return line + head + 2 + len(body), line, head, 2, len(body)
}

// hpackBlock 用官方编码器把一组头压成 HPACK 块；同一个 encoder 连续调用就是同一条连接上的连续请求。
func hpackBlock(enc *hpack.Encoder, buf *bytes.Buffer, hs []header) int {
	buf.Reset()
	for _, h := range hs {
		_ = enc.WriteField(hpack.HeaderField{Name: h.name, Value: h.value})
	}
	return buf.Len()
}

func main() {
	body := `{"sku":"sku-9","qty":2,"trace_id":"7f3a2c1e-9b4d-4c8a"}`
	req := &orderv1.CreateOrderRequest{Sku: "sku-9", Qty: 2, TraceId: "7f3a2c1e-9b4d-4c8a"}
	pb, _ := proto.Marshal(req)

	// ① HTTP/1.1 + JSON：纯文本
	total, line, head, blank, bdy := textRequestBytes("/v1/orders", body)
	fmt.Println("=== ① HTTP/1.1 + JSON（文本，未压缩）===")
	fmt.Printf("  请求行 POST /v1/orders HTTP/1.1      %3d 字节\n", line)
	fmt.Printf("  头部 host/content-type/length + 3 条 %3d 字节\n", head)
	fmt.Printf("  空行                                %3d 字节\n", blank)
	fmt.Printf("  正文（JSON）                        %3d 字节\n", bdy)
	fmt.Printf("  合计                                %3d 字节\n\n", total)

	// ② HTTP/2 + JSON：头走 HPACK，正文还是同一段 JSON
	jsonH := append([]header{{":method", "POST"}, {":path", "/v1/orders"}, {":scheme", "http"}, {":authority", "127.0.0.1:18082"}, {"content-type", "application/json"}}, common...)
	var buf bytes.Buffer
	enc := hpack.NewEncoder(&buf)
	first := hpackBlock(enc, &buf, jsonH)
	firstBody := len(body)
	second := hpackBlock(enc, &buf, jsonH)
	secondBody := len(body)
	const frameHead = 9 // 每个帧的帧头：长度 3 + 类型 1 + 标志 1 + 流号 4
	fmt.Println("=== ② HTTP/2 + JSON（头走 HPACK，正文同一段 JSON）===")
	fmt.Printf("  第一条：头部块 %3d + HEADERS 帧头 %d + DATA 帧头 %d + 正文 %3d = %3d 字节\n",
		first, frameHead, frameHead, firstBody, first+2*frameHead+firstBody)
	fmt.Printf("  第二条：头部块 %3d + HEADERS 帧头 %d + DATA 帧头 %d + 正文 %3d = %3d 字节\n\n",
		second, frameHead, frameHead, secondBody, second+2*frameHead+secondBody)

	// ③ gRPC：protobuf 消息 + 5 字节帧头 + HPACK 头（协议自带的 te: trailers 也要算上）
	grpcH := append([]header{{":method", "POST"}, {":path", "/order.v1.OrderService/CreateOrder"}, {":scheme", "http"}, {":authority", "127.0.0.1:18083"}, {"content-type", "application/grpc"}, {"te", "trailers"}, {"grpc-timeout", "250m"}}, common...)
	var gbuf bytes.Buffer
	genc := hpack.NewEncoder(&gbuf)
	gFirst := hpackBlock(genc, &gbuf, grpcH)
	gSecond := hpackBlock(genc, &gbuf, grpcH)
	fmt.Println("=== ③ gRPC（protobuf + 5 字节帧头 + HPACK 头）===")
	fmt.Printf("  protobuf 消息体（3 个字段，字段号代替字段名）  %3d 字节\n", len(pb))
	fmt.Printf("  gRPC 帧头（压缩标志 1 + 消息长度 4）           %3d 字节\n", 5)
	fmt.Printf("  第一条：头部块 %3d + HEADERS 帧头 %d + 帧头 5 + 消息 %3d = %3d 字节\n",
		gFirst, frameHead, len(pb), gFirst+frameHead+5+len(pb))
	fmt.Printf("  第二条：头部块 %3d + HEADERS 帧头 %d + 帧头 5 + 消息 %3d = %3d 字节\n\n",
		gSecond, frameHead, len(pb), gSecond+frameHead+5+len(pb))

	fmt.Println("=== 同一批内容，四种写法的合计（字节/请求）===")
	fmt.Printf("%-28s %6s %6s\n", "写法", "第一条", "第二条起")
	fmt.Printf("%-28s %6d %6d\n", "HTTP/1.1 + JSON", total, total)
	fmt.Printf("%-28s %6d %6d\n", "HTTP/2 + JSON", first+2*frameHead+firstBody, second+2*frameHead+secondBody)
	fmt.Printf("%-28s %6d %6d\n", "gRPC", gFirst+frameHead+5+len(pb), gSecond+frameHead+5+len(pb))
	fmt.Printf("\n（不含连接建立时的 SETTINGS / 窗口更新帧：那部分按连接摊销，一个连接跑得越久越接近 0）\n")
}
