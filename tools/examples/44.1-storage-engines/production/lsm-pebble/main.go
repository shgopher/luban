package main

import (
    "errors"
    "fmt"
    "os"
    "github.com/cockroachdb/pebble"
)

const val = "value-00000-payload-xxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx"

func brief(db *pebble.DB, label string) {
    fmt.Printf("===== %s =====\n", label)
    fmt.Println(db.Metrics().String())
}

func main() {
    dir := "/root/luban441/prod-db"
    os.RemoveAll(dir)
    opts := &pebble.Options{ MemTableSize: 512<<10, L0CompactionThreshold: 4, L0StopWritesThreshold: 12 }
    db, err := pebble.Open(dir, opts)
    if err != nil { panic(err) }

    // 阶段1：写 20000 条（顺序）
    for i := 0; i < 20000; i++ {
        k := fmt.Sprintf("user%05d", i)
        if err := db.Set([]byte(k), []byte(val), pebble.NoSync); err != nil { panic(err) }
    }
    db.Flush()
    brief(db, "阶段1 写2万条顺序键并flush")

    // 阶段2：重写同一批 key 两遍（覆盖写），制造重叠 SST，逼出 compaction
    for round := 0; round < 2; round++ {
        for i := 0; i < 20000; i++ {
            k := fmt.Sprintf("user%05d", i)
            if err := db.Set([]byte(k), []byte(val), pebble.NoSync); err != nil { panic(err) }
        }
        db.Flush()
    }
    brief(db, "阶段2 覆盖写两遍后")

    // 阶段3：点读存在 + 不存在的 key
    for _, key := range []string{"user12345", "user00000", "user19999"} {
        v, c, err := db.Get([]byte(key))
        if err == nil { fmt.Printf("GET %s -> %s\n", key, string(v[:18])); c.Close() }
    }
    missing := 0
    for i := 0; i < 1000; i++ {
        _, _, err := db.Get([]byte(fmt.Sprintf("notexist%05d", i)))
        if errors.Is(err, pebble.ErrNotFound) { missing++ }
    }
    fmt.Printf("point-read 1000 missing keys -> %d ErrNotFound\n", missing)
    brief(db, "阶段3 点读1000个不存在的key后")

    // 阶段4：关闭后重开（崩溃恢复路径）
    if err := db.Close(); err != nil { panic(err) }
    db2, err := pebble.Open(dir, opts)
    if err != nil { panic(err) }
    v, c, err := db2.Get([]byte("user12345"))
    fmt.Printf("REOPEN GET user12345 -> %s err=%v\n", string(v[:18]), err)
    c.Close()
    brief(db2, "阶段4 关闭重开后")
    db2.Close()
}
