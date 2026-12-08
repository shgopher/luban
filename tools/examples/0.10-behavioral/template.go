package main

import (
	"fmt"
)

// 嵌入版本：Base.Run 里的 b 静态类型是 *Base，永远调不到 CSV.parse。
type Base struct{}

func (b *Base) parse(row string) string { return "base:" + row }
func (b *Base) Run(rows []string) {
	for _, r := range rows {
		fmt.Println("   " + b.parse(r))
	}
}

type CSV struct{ *Base }

func (c *CSV) parse(row string) string { return "csv:" + row }

// 钩子版本：可变步骤是字段，由调用方注入。
type Importer struct {
	Parse func(row string) (Record, error)
	Save  func(Record) error
}

func (im Importer) Run(rows []string) (int, error) {
	n := 0
	for _, r := range rows {
		rec, err := im.Parse(r)
		if err != nil {
			return n, err
		}
		if err := im.Save(rec); err != nil {
			return n, err
		}
		n++
	}
	return n, nil
}

type Record struct{ Row string }
