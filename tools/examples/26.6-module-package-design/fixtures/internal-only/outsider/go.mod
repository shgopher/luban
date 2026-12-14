module example.com/outsider

go 1.21

require example.com/shop-internal v0.0.0

replace example.com/shop-internal => ../shop
