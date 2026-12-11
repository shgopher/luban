// 46.6 生产版三：全链路删除（合规级）
//
// 输入是一份"数据分布地图"（map.json）：一个用户的数据都落在哪些主库表、
// 派生表、对象存储前缀；哪些东西不能逐条删（备份、缓存），各自的策略是什么。
// 程序按地图逐个落点执行，最后写一条删除凭证（deletion_log），并输出 JSON 报告。
//
// 用法：
//
//	go run . -user 42 -dry-run        # 只列计划，不动任何数据（可退的开关）
//	go run . -user 42                 # 真删，写凭证，任何落点失败退出码 1
package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"time"

	_ "github.com/go-sql-driver/mysql"
	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
)

// target 是地图里的一个"落点"：这个用户的数据会出现在这里
type target struct {
	Name   string `json:"name"`             // 人话名：进报告
	Kind   string `json:"kind"`             // mysql | s3
	Role   string `json:"role"`             // main | derived
	Table  string `json:"table,omitempty"`  // mysql：库.表
	Column string `json:"column,omitempty"` // mysql：按哪一列匹配 user
	Bucket string `json:"bucket,omitempty"` // s3：桶
	Prefix string `json:"prefix,omitempty"` // s3：前缀模板，{user} 会替换
}

// keep 描述"不能逐条删"的落点：备份、缓存。策略写在地图里，程序只负责在报告里带出来
type keep struct {
	Name   string `json:"name"`
	Policy string `json:"policy"`
	Why    string `json:"why"`
}

type dataMap struct {
	Version      string   `json:"version"`
	Owner        string   `json:"owner"`
	Targets      []target `json:"targets"`
	NotDeletable []keep   `json:"not_deletable"`
}

// result 记一个落点的执行结果，原样进报告和凭证
type result struct {
	Target  string `json:"target"`
	Kind    string `json:"kind"`
	Role    string `json:"role"`
	Deleted int64  `json:"deleted"`         // mysql 行数 / s3 对象数
	Err     string `json:"error,omitempty"` // 非空 = 这个落点失败了
}

type report struct {
	User         int64    `json:"user"`
	DryRun       bool     `json:"dry_run"`
	Executor     string   `json:"executor"`
	Results      []result `json:"results"`
	NotDeletable []keep   `json:"not_deletable_policy"`
	Partial      bool     `json:"partial"`
	At           string   `json:"at"`
}

func main() {
	user := flag.Int64("user", 0, "要删除的用户 ID")
	mapFile := flag.String("map", "map.json", "数据分布地图")
	dryRun := flag.Bool("dry-run", false, "只列计划，不动数据")
	dsn := flag.String("dsn", "root:root123@tcp(127.0.0.1:3467)/gdpr?parseTime=true", "凭证表所在库")
	endpoint := flag.String("s3", "127.0.0.1:9004", "对象存储 endpoint")
	accessKey := flag.String("s3-key", "minioadmin", "对象存储 AccessKey")
	secretKey := flag.String("s3-secret", "minioadmin", "对象存储 SecretKey")
	executor := flag.String("executor", "gdpr-job", "执行人标识（进凭证）")
	flag.Parse()

	if *user == 0 {
		fmt.Fprintln(os.Stderr, "缺 -user")
		os.Exit(2)
	}
	raw, err := os.ReadFile(*mapFile)
	if err != nil {
		fmt.Fprintf(os.Stderr, "读地图失败: %v\n", err)
		os.Exit(2)
	}
	var m dataMap
	if err := json.Unmarshal(raw, &m); err != nil {
		fmt.Fprintf(os.Stderr, "地图格式错: %v\n", err)
		os.Exit(2)
	}

	db, err := sql.Open("mysql", *dsn)
	if err != nil {
		fmt.Fprintf(os.Stderr, "连 MySQL 失败: %v\n", err)
		os.Exit(2)
	}
	defer db.Close()
	if err := db.PingContext(context.Background()); err != nil {
		fmt.Fprintf(os.Stderr, "MySQL 不通: %v\n", err)
		os.Exit(2)
	}

	s3c, err := minio.New(*endpoint, &minio.Options{
		Creds:  credentials.NewStaticV4(*accessKey, *secretKey, ""),
		Secure: false,
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "连对象存储失败: %v\n", err)
		os.Exit(2)
	}

	fmt.Printf("地图 v%s（维护人：%s）：用户 %d 的数据登记在 %d 个落点，另有 %d 个不逐条删\n\n",
		m.Version, m.Owner, *user, len(m.Targets), len(m.NotDeletable))

	rep := report{
		User: *user, DryRun: *dryRun, Executor: *executor,
		Results: make([]result, 0, len(m.Targets)),
		At:      time.Now().UTC().Format(time.RFC3339),
	}
	for _, t := range m.Targets {
		switch t.Kind {
		case "mysql":
			rep.Results = append(rep.Results, runMySQL(db, t, *user, *dryRun))
		case "s3":
			rep.Results = append(rep.Results, runS3(s3c, context.Background(), t, *user, *dryRun))
		default:
			rep.Results = append(rep.Results, result{Target: t.Name, Kind: t.Kind, Err: "未知 kind: " + t.Kind})
		}
	}
	rep.NotDeletable = m.NotDeletable
	for _, r := range rep.Results {
		if r.Err != "" {
			rep.Partial = true
		}
	}

	out, _ := json.MarshalIndent(rep, "", "  ")
	fmt.Println(string(out))

	if !*dryRun {
		if err := writeVoucher(db, rep); err != nil {
			fmt.Fprintf(os.Stderr, "写凭证失败: %v\n", err)
			os.Exit(1)
		}
		fmt.Printf("# 凭证已写入 gdpr.deletion_log（partial=%v）\n", rep.Partial)
	}

	if rep.Partial {
		os.Exit(1) // 有落点失败：退出码非 0，调度层据此报警重跑
	}
}

func runMySQL(db *sql.DB, t target, user int64, dry bool) result {
	r := result{Target: t.Name, Kind: t.Kind, Role: t.Role}
	var n int64
	err := db.QueryRow(
		"SELECT COUNT(*) FROM "+t.Table+" WHERE "+t.Column+" = ?", user).Scan(&n)
	if err != nil {
		r.Err = err.Error()
		return r
	}
	r.Deleted = n
	if dry {
		return r
	}
	res, err := db.Exec(
		"DELETE FROM "+t.Table+" WHERE "+t.Column+" = ?", user)
	if err != nil {
		r.Err = err.Error()
		return r
	}
	affected, _ := res.RowsAffected()
	r.Deleted = affected
	return r
}

func runS3(s3c *minio.Client, ctx context.Context, t target, user int64, dry bool) result {
	r := result{Target: t.Name, Kind: t.Kind, Role: t.Role}
	prefix := fmt.Sprintf(t.Prefix, user)
	bucket := t.Bucket
	opts := minio.ListObjectsOptions{Prefix: prefix, Recursive: true}

	var names []string
	for obj := range s3c.ListObjects(ctx, bucket, opts) {
		if obj.Err != nil {
			r.Err = obj.Err.Error()
			return r
		}
		names = append(names, obj.Key)
	}
	r.Deleted = int64(len(names))
	if dry {
		return r
	}
	for _, key := range names {
		if err := s3c.RemoveObject(ctx, bucket, key, minio.RemoveObjectOptions{}); err != nil {
			r.Err = fmt.Sprintf("删 %s 失败: %v", key, err)
			return r // 记录失败点退出码非 0；已删的对象不回滚（删除是幂等的，重跑无害）
		}
	}
	return r
}

func writeVoucher(db *sql.DB, rep report) error {
	scope, _ := json.Marshal(rep.Results)
	_, err := db.Exec(`INSERT INTO gdpr.deletion_log
		(user_id, executor, scope_json, partial, deleted_at)
		VALUES (?, ?, ?, ?, NOW())`,
		rep.User, rep.Executor, string(scope), rep.Partial)
	return err
}
