package main

// doc 是可编辑对象；快照要能独立于原对象。
type doc struct {
	Tags []string
	Meta map[string]string
}

// snapshotShallow 只复制结构体头，切片和 map 仍共享底层数据。
func (d doc) snapshotShallow() doc { return d }

// snapshotDeep 复制切片与 map，快照与原对象互不影响。
func (d doc) snapshotDeep() doc {
	tags := append([]string(nil), d.Tags...)
	meta := make(map[string]string, len(d.Meta))
	for k, v := range d.Meta {
		meta[k] = v
	}
	return doc{Tags: tags, Meta: meta}
}
