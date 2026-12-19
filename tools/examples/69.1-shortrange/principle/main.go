// 69.1 短距与低功耗协议：原理版（纯 Go 标准库）。
// 用 Semtech 的 LoRaWAN 空气时间公式和库仑记账，算清同一个 20 字节遥测
// 在 LoRaWAN 不同扩频因子（SF）与 BLE 不同连接间隔下各耗多少电。
package main

import (
	"fmt"
	"math"
)

const (
	batteryMAh   = 2000.0
	usableRatio  = 0.70 // 锂电池只按 70% 可用容量算
	loraTXmA     = 40.0 // +14 dBm 发射电流，典型量级
	loraSleepmA  = 0.002
	bleEventMs   = 3.0 // 一次连接事件射频开 3 ms（假设，按芯片手册校准）
	bleEventmA   = 15.0
	bleBaselined = 0.02 // mA，广播与 MCU 睡眠基线
	payloadBytes = 20
)

// loraAirtimeMs 按 Semtech AN1200.13 的公式算 LoRa 帧空气时间。
// sf 扩频因子，bw 带宽（Hz），cr 编码率分子（1 表示 4/5），preamble 前导符号数。
func loraAirtimeMs(sf, bw, cr, preamble, payload int, crc bool) float64 {
	tsym := math.Pow(2, float64(sf)) / float64(bw) * 1000 // ms
	var de int
	if sf >= 11 && bw == 125000 {
		de = 1 // 低数据率优化：SF11/SF12 在 125 kHz 下打开
	}
	crcV, ihV := 0, 0
	if crc {
		crcV = 1
	}
	num := 8*payload - 4*sf + 28 + 16*crcV - 20*ihV
	den := 4 * (sf - 2*de)
	symb := 8 + int(math.Max(math.Ceil(float64(num)/float64(den))*float64(cr+4), 0))
	tPreamble := float64(preamble+4) * tsym // +4.25 近似为 +4 再补 0.25
	tPreamble += 0.25 * tsym
	tPayload := float64(symb) * tsym
	return tPreamble + tPayload
}

func main() {
	usable := batteryMAh * usableRatio
	fmt.Println("[69.1-shortrange] 短距与低功耗协议 · 原理版（纯 Go，固定输入）")
	fmt.Printf("假设：电池 %.0f mAh、可用 %.0f%%=%.0f mAh；LoRaWAN %.0f mA 发射 / %.3f mA 睡眠；BLE 每次事件 %.0f ms@%.0f mA + 基线 %.2f mA；业务负载 %d B/条\n\n",
		batteryMAh, usableRatio*100, usable, loraTXmA, loraSleepmA, bleEventMs, bleEventmA, bleBaselined, payloadBytes)

	fmt.Println("== A) LoRaWAN EU868（125 kHz，CR 4/5，前导 8，带 CRC），每 15 分钟 1 条 = 96 条/天，1% 占空比 = 36 s/小时 = 600 ms/分钟 = 10 ms/秒 ==")
	for _, sf := range []int{7, 9, 12} {
		toa := loraAirtimeMs(sf, 125000, 1, 8, payloadBytes, true)
		perHour := 3600000.0 / toa * 0.01 // 1 小时 = 3600000 ms，再乘 1% 占空比
		perMin := perHour / 60
		daily := 96*loraTXmA*(toa/1000.0)/3600.0 + loraSleepmA*24
		days := usable / daily
		fmt.Printf("  SF%-2d ToA=%.1f ms  1%% 占空比上限 %.1f 条/分钟（%.0f 条/小时）  96 条/天耗电 %.3f mAh/天 → 续航 %.1f 年\n",
			sf, toa, perMin, perHour, daily, days/365.25)
	}

	fmt.Println("\n== B) BLE 连接间隔：每次连接事件一次射频开关，事件数 = 86400/间隔(s) ==")
	for _, interval := range []float64{1, 10, 30} {
		events := 86400.0 / interval
		eventDaily := events * bleEventmA * (bleEventMs / 1000.0) / 3600.0
		baseDaily := bleBaselined * 24
		daily := eventDaily + baseDaily
		days := usable / daily
		fmt.Printf("  间隔 %2.0fs  事件 %6.0f 次/天  事件耗电 %.3f + 基线 %.3f = %.3f mAh/天 → 续航 %.1f 年\n",
			interval, events, eventDaily, baseDaily, daily, days/365.25)
	}

	fmt.Println("\n== C) 结论（同一 20 B 遥测、同一块电池）==")
	sf7 := loraAirtimeMs(7, 125000, 1, 8, payloadBytes, true)
	sf12 := loraAirtimeMs(12, 125000, 1, 8, payloadBytes, true)
	sf7Rate := 3600000.0 / sf7 * 0.01
	sf12Rate := 3600000.0 / sf12 * 0.01
	fmt.Printf("  LoRaWAN SF7 空气时间是 SF12 的 1/%.1f，1%% 占空比下每小时能传 %.1f 倍（%.0f 条/小时 vs %.1f 条/小时；SF7=%.1f ms，SF12=%.1f ms）\n",
		sf12/sf7, sf7Rate/sf12Rate, sf7Rate, sf12Rate, sf7, sf12)
	fmt.Printf("  BLE 1 s 连接间隔每天 86,400 次事件，是 30 s 间隔的 30 倍事件数；短距协议省的是「距离与拓扑」，不是「高频连接的电池」\n")
}
