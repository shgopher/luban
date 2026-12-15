// 生产版：用真实纠删码库 klauspost/reedsolomon v1.14.2 对真实文件编码、缺块重建、校验。
// 用法：
//   ecdemo encode <src-file> <dir> <k> <m>
//   ecdemo rebuild <dir> <out-file> <k> <m>
//   ecdemo verify <dir> <k> <m>
// 退出码：0 成功；2 缺块超限；3 校验发现坏块；4 参数 / IO 错误。
package main

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/klauspost/reedsolomon"
)

func shardPath(dir string, i int) string {
	return filepath.Join(dir, fmt.Sprintf("shard_%02d.bin", i))
}

func sumHex(b []byte) string {
	s := sha256.Sum256(b)
	return fmt.Sprintf("%x", s[:])
}

func load(dir string, total int) ([][]byte, []string, error) {
	shards := make([][]byte, total)
	var missing []string
	for i := 0; i < total; i++ {
		p := shardPath(dir, i)
		b, err := os.ReadFile(p)
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				missing = append(missing, filepath.Base(p))
				continue
			}
			return nil, nil, fmt.Errorf("read %s: %w", p, err)
		}
		shards[i] = b
	}
	return shards, missing, nil
}

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: ecdemo encode|rebuild|verify ...")
		os.Exit(4)
	}
	cmd := os.Args[1]
	switch cmd {
	case "encode":
		if len(os.Args) != 6 {
			fmt.Fprintln(os.Stderr, "usage: ecdemo encode <src> <dir> <k> <m>")
			os.Exit(4)
		}
		src, dir := os.Args[2], os.Args[3]
		k, e1 := strconv.Atoi(os.Args[4])
		m, e2 := strconv.Atoi(os.Args[5])
		if e1 != nil || e2 != nil || k < 1 || m < 1 {
			fmt.Fprintln(os.Stderr, "bad k/m")
			os.Exit(4)
		}
		data, err := os.ReadFile(src)
		if err != nil {
			fmt.Fprintf(os.Stderr, "read src: %v\n", err)
			os.Exit(4)
		}
		rs, err := reedsolomon.New(k, m)
		if err != nil {
			fmt.Fprintf(os.Stderr, "new rs: %v\n", err)
			os.Exit(4)
		}
		parts, err := rs.Split(data)
		if err != nil {
			fmt.Fprintf(os.Stderr, "split: %v\n", err)
			os.Exit(4)
		}
		shards := make([][]byte, k+m)
		copy(shards[:k], parts)
		for i := k; i < k+m; i++ {
			shards[i] = make([]byte, len(parts[0])) // 校验块必须与数据块等长
		}
		if err := rs.Encode(shards); err != nil {
			fmt.Fprintf(os.Stderr, "encode: %v\n", err)
			os.Exit(4)
		}
		if err := os.MkdirAll(dir, 0755); err != nil {
			fmt.Fprintf(os.Stderr, "mkdir: %v\n", err)
			os.Exit(4)
		}
		var size int64
		for i, s := range shards {
			if err := os.WriteFile(shardPath(dir, i), s, 0644); err != nil {
				fmt.Fprintf(os.Stderr, "write shard %d: %v\n", i, err)
				os.Exit(4)
			}
			size += int64(len(s))
		}
		meta := fmt.Sprintf("size=%d\nsrc_sha256=%s\nk=%d\nm=%d\n", len(data), sumHex(data), k, m)
		if err := os.WriteFile(filepath.Join(dir, "meta.txt"), []byte(meta), 0644); err != nil {
			fmt.Fprintf(os.Stderr, "write meta: %v\n", err)
			os.Exit(4)
		}
		fmt.Printf("encoded: src_bytes=%d k=%d m=%d shards=%d shard_bytes=%d stored_bytes=%d src_sha256=%s\n",
			len(data), k, m, k+m, len(shards[0]), size, sumHex(data))

	case "rebuild":
		if len(os.Args) != 6 {
			fmt.Fprintln(os.Stderr, "usage: ecdemo rebuild <dir> <out> <k> <m>")
			os.Exit(4)
		}
		dir, out := os.Args[2], os.Args[3]
		k, e1 := strconv.Atoi(os.Args[4])
		m, e2 := strconv.Atoi(os.Args[5])
		if e1 != nil || e2 != nil || k < 1 || m < 1 {
			fmt.Fprintln(os.Stderr, "bad k/m")
			os.Exit(4)
		}
		metaBytes, err := os.ReadFile(filepath.Join(dir, "meta.txt"))
		if err != nil {
			fmt.Fprintf(os.Stderr, "read meta: %v\n", err)
			os.Exit(4)
		}
		var size int
		var srcSum string
		for _, line := range strings.Split(string(metaBytes), "\n") {
			if strings.HasPrefix(line, "size=") {
				size, _ = strconv.Atoi(strings.TrimPrefix(line, "size="))
			}
			if strings.HasPrefix(line, "src_sha256=") {
				srcSum = strings.TrimPrefix(line, "src_sha256=")
			}
		}
		shards, missing, err := load(dir, k+m)
		if err != nil {
			fmt.Fprintf(os.Stderr, "load: %v\n", err)
			os.Exit(4)
		}
		rs, err := reedsolomon.New(k, m)
		if err != nil {
			fmt.Fprintf(os.Stderr, "new rs: %v\n", err)
			os.Exit(4)
		}
		if err := rs.Reconstruct(shards); err != nil {
			fmt.Printf("rebuild_failed: available=%d/%d missing=%s err=%v\n", k+m-len(missing), k+m, strings.Join(missing, ","), err)
			os.Exit(2)
		}
		var buf bytes.Buffer
		if err := rs.Join(&buf, shards[:k], size); err != nil {
			fmt.Fprintf(os.Stderr, "join: %v\n", err)
			os.Exit(4)
		}
		data := buf.Bytes()
		if err := os.WriteFile(out, data, 0644); err != nil {
			fmt.Fprintf(os.Stderr, "write out: %v\n", err)
			os.Exit(4)
		}
		got := sumHex(data)
		fmt.Printf("rebuilt: available=%d/%d missing=%s out_bytes=%d out_sha256=%s src_sha256=%s identical=%v\n",
			k+m-len(missing), k+m, strings.Join(missing, ","), len(data), got, srcSum, got == srcSum)

	case "verify":
		if len(os.Args) != 5 {
			fmt.Fprintln(os.Stderr, "usage: ecdemo verify <dir> <k> <m>")
			os.Exit(4)
		}
		dir := os.Args[2]
		k, e1 := strconv.Atoi(os.Args[3])
		m, e2 := strconv.Atoi(os.Args[4])
		if e1 != nil || e2 != nil || k < 1 || m < 1 {
			fmt.Fprintln(os.Stderr, "bad k/m")
			os.Exit(4)
		}
		shards, missing, err := load(dir, k+m)
		if err != nil {
			fmt.Fprintf(os.Stderr, "load: %v\n", err)
			os.Exit(4)
		}
		rs, err := reedsolomon.New(k, m)
		if err != nil {
			fmt.Fprintf(os.Stderr, "new rs: %v\n", err)
			os.Exit(4)
		}
		ok, err := rs.Verify(shards)
		if err != nil || !ok || len(missing) > 0 {
			fmt.Printf("verify: all_shards_verifiable=false missing=%s err=%v\n", strings.Join(missing, ","), err)
			os.Exit(3)
		}
		fmt.Println("verify: all_shards_verifiable=true missing=none err=<nil>")

	default:
		fmt.Fprintln(os.Stderr, "unknown command")
		os.Exit(4)
	}
}
