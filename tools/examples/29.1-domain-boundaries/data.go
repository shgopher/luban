package main

// fields 是一张共享 products 表的 20 个字段，以及每个字段被哪些上下文真正读取。
// 数据是典型电商商品表的用法示例，换成你自己的表即可复算。
var fields = map[string][]string{
	"id":           {"catalog", "inventory", "marketing", "trade"},
	"title":        {"catalog", "marketing", "trade"},
	"sub_title":    {"catalog", "marketing"},
	"description":  {"catalog", "marketing"},
	"brand_id":     {"catalog", "marketing"},
	"category_id":  {"catalog", "marketing"},
	"image_urls":   {"catalog", "marketing", "trade"},
	"attrs_json":   {"catalog", "marketing"},
	"list_price":   {"catalog", "marketing"},
	"sale_price":   {"catalog", "marketing", "trade"},
	"promo_price":  {"marketing", "trade"},
	"cost":         {"marketing"},
	"on_hand":      {"inventory"},
	"locked":       {"inventory"},
	"warehouse_id": {"inventory"},
	"weight_g":     {"inventory", "trade"},
	"tax_code":     {"trade"},
	"status":       {"catalog"},
	"audit_status": {"catalog"},
	"supplier_id":  {"inventory"},
}

var contexts = []string{"catalog", "inventory", "marketing", "trade"}
