package main

// Template 是「模板对象」：从一份基础配置复制出各环境的副本。
type Template struct {
	Name string
	Tags []string
	Meta map[string]string
}

// CloneShallow 只复制结构体头，Tags / Meta 仍指向同一份底层数据。
func (t *Template) CloneShallow() *Template { c := *t; return &c }

// Clone 深拷贝：切片与 map 都重新分配。
func (t *Template) Clone() *Template {
	c := *t
	c.Tags = append([]string(nil), t.Tags...)
	c.Meta = make(map[string]string, len(t.Meta))
	for k, v := range t.Meta {
		c.Meta[k] = v
	}
	return &c
}

func newBase() *Template {
	return &Template{Name: "svc", Tags: []string{"prod"}, Meta: map[string]string{"team": "infra"}}
}
