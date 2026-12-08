package main

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"net"
)

type frame struct {
	Method  string          `json:"method"`
	Payload json.RawMessage `json:"payload"`
}

type addArgs struct{ A, B int64 }
type addReply struct{ Sum int64 }

func writeFrame(w io.Writer, v any) (int, error) {
	body, err := json.Marshal(v)
	if err != nil {
		return 0, err
	}
	var hdr [4]byte
	binary.BigEndian.PutUint32(hdr[:], uint32(len(body)))
	if _, err := w.Write(hdr[:]); err != nil {
		return 0, err
	}
	n, err := w.Write(body)
	return 4 + n, err
}

func readFrame(r io.Reader, v any) (int, error) {
	var hdr [4]byte
	if _, err := io.ReadFull(r, hdr[:]); err != nil {
		return 0, err
	}
	n := binary.BigEndian.Uint32(hdr[:])
	body := make([]byte, n)
	if _, err := io.ReadFull(r, body); err != nil {
		return 0, err
	}
	return 4 + int(n), json.Unmarshal(body, v)
}

func serve(conn net.Conn) {
	defer conn.Close()
	for {
		var req frame
		if _, err := readFrame(conn, &req); err != nil {
			return
		}
		switch req.Method {
		case "Add":
			var a addArgs
			json.Unmarshal(req.Payload, &a)
			writeFrame(conn, addReply{Sum: a.A + a.B})
		default:
			writeFrame(conn, map[string]string{"error": "unknown method"})
		}
	}
}

func main() {
	client, server := net.Pipe()
	go serve(server)

	reqSize, _ := writeFrame(client, frame{Method: "Add", Payload: must(json.Marshal(addArgs{2, 3}))})
	var reply addReply
	respSize, _ := readFrame(client, &reply)
	fmt.Printf("① 一次 Add(2,3)：请求 %d 字节 + 响应 %d 字节，结果 %d\n", reqSize, respSize, reply.Sum)

	type user struct {
		ID   int64
		Name string
		Age  int32
		City string
	}
	u := user{1001, "张三", 32, "上海"}
	js, _ := json.Marshal(u)
	var bin []byte
	bin = append(bin, byte(u.ID), byte(u.ID>>8))
	bin = append(bin, byte(len(u.Name)))
	bin = append(bin, u.Name...)
	bin = append(bin, byte(u.Age))
	bin = append(bin, byte(len(u.City)))
	bin = append(bin, u.City...)
	fmt.Printf("② 同一个 user：JSON %d 字节，二进制 %d 字节（%.1f 倍）\n", len(js), len(bin), float64(len(js))/float64(len(bin)))
	fmt.Printf("   JSON：%s\n", js)
}
func must(b []byte, err error) []byte {
	if err != nil {
		panic(err)
	}
	return b
}
