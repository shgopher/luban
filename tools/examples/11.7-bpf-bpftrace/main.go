package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"log"

	"github.com/cilium/ebpf"
	"github.com/cilium/ebpf/link"
	"github.com/cilium/ebpf/ringbuf"
	"github.com/cilium/ebpf/rlimit"
)

// 与 execve.h 里的 struct event 逐字段对齐：8 + 16 + 64 = 88 字节。
type event struct {
	Pid   uint32
	Uid   uint32
	Comm  [16]byte
	Fname [64]byte
}

func main() {
	// 非 root 的容器里通常需要；root 上调也无害。
	if err := rlimit.RemoveMemlock(); err != nil {
		log.Fatal(err)
	}

	// Go 侧只负责加载、挂载、读事件；内核态那段仍由 clang 编成 execve.bpf.o。
	spec, err := ebpf.LoadCollectionSpec("execve.bpf.o")
	if err != nil {
		log.Fatal(err)
	}
	coll, err := ebpf.NewCollection(spec)
	if err != nil {
		log.Fatal(err)
	}
	defer coll.Close()

	tp, err := link.Tracepoint("syscalls", "sys_enter_execve", coll.Programs["handle_execve"], nil)
	if err != nil {
		log.Fatal(err)
	}
	defer tp.Close()

	rd, err := ringbuf.NewReader(coll.Maps["events"])
	if err != nil {
		log.Fatal(err)
	}
	defer rd.Close()

	fmt.Println("Go 侧已挂载，等待 3 条 execve 事件……")
	for i := 0; i < 3; i++ {
		rec, err := rd.Read()
		if err != nil {
			log.Fatal(err)
		}
		var e event
		if err := binary.Read(bytes.NewReader(rec.RawSample), binary.LittleEndian, &e); err != nil {
			log.Fatal(err)
		}
		fmt.Printf("PID=%-6d UID=%-5d COMM=%-12s FILE=%s\n",
			e.Pid, e.Uid, cstr(e.Comm[:]), cstr(e.Fname[:]))
	}
}

func cstr(b []byte) string {
	if i := bytes.IndexByte(b, 0); i >= 0 {
		b = b[:i]
	}
	return string(b)
}
