// contract 是内核与动态插件共享的契约包：宿主和 .so 必须 import 同一份。
package contract

const SPI = "notify/v1"

// Plugin 与原理版同形；插件包里用 var Impl 导出实现供宿主 Lookup。
type Plugin interface {
	Name() string
	Handle(to, msg string) string
}
