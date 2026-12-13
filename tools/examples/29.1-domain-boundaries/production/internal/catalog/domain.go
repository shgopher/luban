// 目录上下文的领域模型。它只能被 example.com/luban291/production 自己 import。
package domain

// Product 是目录里的商品：展示用，与库存/交易里的同名类型不是同一个东西。
type Product struct {
	ID        string
	Title     string
	SalePrice int
}
