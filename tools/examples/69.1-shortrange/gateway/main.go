// 69.1 短距与低功耗协议 · 生产版协议网关（Go 标准库）：
// 解析真实的 BLE 广播 AD 结构、LoRaWAN 1.0.x 上行帧（AES-CMAC 校验 MIC）、
// Zigbee ZCL 报告帧，校验通过后桥接到 MQTT（Mosquitto 2.0.18）。
// 失败路径：LoRaWAN MIC 被改一个字节 → 丢弃；BLE AD 长度越界 → 拒绝；
// LoRaWAN 1% 占空比预算用尽 → 丢弃并记 denied；-mode=shadow 只解析不发布（可退）。
package main

import (
	"bytes"
	"crypto/aes"
	"crypto/subtle"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"math"
	"net"
	"os"
	"time"
)

// ---------------- AES-CMAC（RFC 4493），LoRaWAN 1.0.x MIC 的基础 ----------------

func xor16(a, b []byte) []byte {
	out := make([]byte, 16)
	for i := range out {
		out[i] = a[i] ^ b[i]
	}
	return out
}

func leftShift(in []byte) []byte {
	out := make([]byte, 16)
	c := byte(0)
	for i := 15; i >= 0; i-- {
		out[i] = in[i]<<1 | c
		c = in[i] >> 7
	}
	return out
}

func cmac(key, msg []byte) []byte {
	blk, _ := aes.NewCipher(key)
	zero := make([]byte, 16)
	L := make([]byte, 16)
	blk.Encrypt(L, zero)
	K1 := leftShift(L)
	if L[0]&0x80 != 0 {
		K1[15] ^= 0x87
	}
	K2 := leftShift(K1)
	if K1[0]&0x80 != 0 {
		K2[15] ^= 0x87
	}
	n := (len(msg) + 15) / 16
	if n == 0 {
		n = 1
	}
	complete := len(msg) > 0 && len(msg)%16 == 0
	last := make([]byte, 16)
	start := (n - 1) * 16
	if complete {
		copy(last, xor16(msg[start:], K1))
	} else {
		rem := msg[start:]
		copy(last, rem)
		last[len(rem)] = 0x80
		copy(last, xor16(last, K2))
	}
	X := make([]byte, 16)
	for i := 0; i < n-1; i++ {
		Y := make([]byte, 16)
		blk.Encrypt(Y, xor16(X, msg[i*16:(i+1)*16]))
		X = Y
	}
	Y := make([]byte, 16)
	blk.Encrypt(Y, xor16(X, last))
	return Y
}

// ---------------- LoRaWAN 1.0.x 帧构造 / 解析 ----------------

type loraKeys struct {
	nwkSKey, appSKey []byte
	devAddr          uint32
	devAddrLE        []byte
}

var demoKeys = loraKeys{
	nwkSKey:   []byte{0x2B, 0x7E, 0x15, 0x16, 0x28, 0xAE, 0xD2, 0xA6, 0xAB, 0xF7, 0x15, 0x88, 0x09, 0xCF, 0x4F, 0x3C},
	appSKey:   []byte{0x2B, 0x7E, 0x15, 0x16, 0x28, 0xAE, 0xD2, 0xA6, 0xAB, 0xF7, 0x15, 0x88, 0x09, 0xCF, 0x4F, 0x3C},
	devAddr:   0x01020304,
	devAddrLE: []byte{0x04, 0x03, 0x02, 0x01},
}

func loraCrypt(key, devAddrLE []byte, fcnt uint32, plain []byte) []byte {
	blk, _ := aes.NewCipher(key)
	out := make([]byte, len(plain))
	for i := 0; i < len(plain); i += 16 {
		ai := make([]byte, 16)
		ai[0] = 0x01
		copy(ai[6:10], devAddrLE)
		binary.LittleEndian.PutUint32(ai[10:14], fcnt)
		ai[15] = byte(i/16 + 1)
		s := make([]byte, 16)
		blk.Encrypt(s, ai)
		n := len(plain) - i
		if n > 16 {
			n = 16
		}
		for j := 0; j < n; j++ {
			out[i+j] = plain[i+j] ^ s[j]
		}
	}
	return out
}

func loraMIC(nwkSKey, devAddrLE []byte, fcnt uint32, msg []byte) []byte {
	b0 := make([]byte, 16)
	b0[0] = 0x49
	copy(b0[6:10], devAddrLE)
	binary.LittleEndian.PutUint32(b0[10:14], fcnt)
	b0[15] = byte(len(msg))
	return cmac(nwkSKey, append(b0, msg...))[:4]
}

func buildLoRaUplink(k loraKeys, fcnt uint32, plain []byte) []byte {
	enc := loraCrypt(k.appSKey, k.devAddrLE, fcnt, plain)
	frame := []byte{0x40} // unconfirmed data up
	frame = append(frame, k.devAddrLE...)
	frame = append(frame, 0x00) // FCtrl：无 ADR / 无 ACK
	fc := []byte{0, 0}
	binary.LittleEndian.PutUint16(fc, uint16(fcnt))
	frame = append(frame, fc...)
	frame = append(frame, 0x02) // FPort 2
	frame = append(frame, enc...)
	frame = append(frame, loraMIC(k.nwkSKey, k.devAddrLE, fcnt, frame)...)
	return frame
}

type loraParsed struct {
	MHDR     string `json:"mhdr"`
	DevAddr  string `json:"dev_addr"`
	FCnt     uint32 `json:"fcnt"`
	FPort    int    `json:"fport"`
	MIC      string `json:"mic"`
	MICValid bool   `json:"mic_valid"`
	Payload  string `json:"payload,omitempty"`
}

func parseLoRaUplink(k loraKeys, frame []byte) (loraParsed, error) {
	var p loraParsed
	if len(frame) < 12 {
		return p, fmt.Errorf("帧太短: %d 字节", len(frame))
	}
	p.MHDR = fmt.Sprintf("0x%02x", frame[0])
	p.DevAddr = fmt.Sprintf("0x%08x", binary.LittleEndian.Uint32(frame[1:5]))
	p.FCnt = uint32(binary.LittleEndian.Uint16(frame[6:8]))
	p.FPort = int(frame[8])
	got := frame[len(frame)-4:]
	want := loraMIC(k.nwkSKey, k.devAddrLE, p.FCnt, frame[:len(frame)-4])
	p.MIC = hex.EncodeToString(got)
	p.MICValid = subtle.ConstantTimeCompare(got, want) == 1
	if !p.MICValid {
		return p, fmt.Errorf("MIC 校验失败: 收到 %s，期望 %s", hex.EncodeToString(got), hex.EncodeToString(want))
	}
	plain := loraCrypt(k.appSKey, k.devAddrLE, p.FCnt, frame[9:len(frame)-4])
	p.Payload = string(plain)
	return p, nil
}

// ---------------- BLE 广播 AD 结构解析 ----------------

type bleParsed struct {
	Flags     string `json:"flags,omitempty"`
	Name      string `json:"name,omitempty"`
	CompanyID string `json:"company_id,omitempty"`
	Battery   int    `json:"battery_pct,omitempty"`
	DoorState int    `json:"door_state,omitempty"`
}

func parseBLEAdv(b []byte) (bleParsed, error) {
	var p bleParsed
	for i := 0; i < len(b); {
		l := int(b[i])
		if l == 0 {
			break
		}
		if l < 1 || i+1+l > len(b) {
			return p, fmt.Errorf("AD 长度越界: offset=%d len=%d total=%d", i, l, len(b))
		}
		typ := b[i+1]
		data := b[i+2 : i+1+l]
		switch typ {
		case 0x01:
			if len(data) != 1 {
				return p, fmt.Errorf("Flags AD 长度应为 1，实际 %d", len(data))
			}
			p.Flags = fmt.Sprintf("0x%02x", data[0])
		case 0x09:
			p.Name = string(data)
		case 0xFF:
			if len(data) < 2 {
				return p, fmt.Errorf("厂商数据缺少 Company ID")
			}
			p.CompanyID = fmt.Sprintf("0x%04x", binary.LittleEndian.Uint16(data[:2]))
			if len(data) >= 4 {
				p.Battery = int(data[2])
				p.DoorState = int(data[3])
			}
		}
		i += 1 + l
	}
	if p.Name == "" {
		return p, fmt.Errorf("缺少 Complete Local Name (0x09)")
	}
	return p, nil
}

// ---------------- Zigbee ZCL 报告帧解析 ----------------

type zclParsed struct {
	FrameControl string `json:"frame_control"`
	Cluster      string `json:"cluster"`
	Seq          int    `json:"seq"`
	Command      string `json:"command"`
	AttrID       string `json:"attr_id"`
	DataType     string `json:"data_type"`
	Value        int    `json:"value"`
}

func parseZCLReport(b []byte, cluster uint16) (zclParsed, error) {
	var p zclParsed
	if len(b) < 7 {
		return p, fmt.Errorf("ZCL 帧太短: %d 字节", len(b))
	}
	fc := b[0]
	p.FrameControl = fmt.Sprintf("0x%02x", fc)
	p.Cluster = fmt.Sprintf("0x%04x", cluster)
	p.Seq = int(b[1])
	p.Command = fmt.Sprintf("0x%02x", b[2])
	if fc&0x03 != 0 {
		return p, fmt.Errorf("不是 Cluster-Specific 帧 (FC=0x%02x)", fc)
	}
	if b[2] != 0x0a {
		return p, fmt.Errorf("不是 Report Attributes 命令 (cmd=0x%02x)", b[2])
	}
	p.AttrID = fmt.Sprintf("0x%04x", binary.LittleEndian.Uint16(b[3:5]))
	dt := b[5]
	p.DataType = fmt.Sprintf("0x%02x", dt)
	switch dt {
	case 0x21: // uint16
		if len(b) < 8 {
			return p, fmt.Errorf("uint16 属性值被截断")
		}
		p.Value = int(binary.LittleEndian.Uint16(b[6:8]))
	case 0x20: // uint8
		p.Value = int(b[6])
	default:
		return p, fmt.Errorf("不支持的属性类型 0x%02x", dt)
	}
	return p, nil
}

// ---------------- 最小 MQTT 3.1.1 发布（QoS 0，仅标准库） ----------------

func mqttPublish(addr, topic string, payload []byte) error {
	conn, err := net.DialTimeout("tcp", addr, 3*time.Second)
	if err != nil {
		return err
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(3 * time.Second))
	clientID := "gw-shortrange-01"
	var body bytes.Buffer
	body.Write([]byte{0x00, 0x04, 'M', 'Q', 'T', 'T', 0x04, 0x02, 0x00, 0x1e})
	body.Write([]byte{byte(len(clientID) >> 8), byte(len(clientID))})
	body.WriteString(clientID)
	connect := append([]byte{0x10, byte(body.Len())}, body.Bytes()...)
	if _, err := conn.Write(connect); err != nil {
		return err
	}
	ack := make([]byte, 4)
	if _, err := io.ReadFull(conn, ack); err != nil {
		return err
	}
	if ack[0] != 0x20 || ack[3] != 0x00 {
		return fmt.Errorf("CONNACK 被拒: %x", ack)
	}
	var pub bytes.Buffer
	pub.Write([]byte{byte(len(topic) >> 8), byte(len(topic))})
	pub.WriteString(topic)
	pub.Write(payload)
	// MQTT 剩余长度用变长编码：消息超过 127 字节要拆成多字节，只写一个 byte 会把帧截坏
	rem := pub.Len()
	remLen := []byte{}
	for {
		b := byte(rem % 128)
		rem /= 128
		if rem > 0 {
			b |= 0x80
		}
		remLen = append(remLen, b)
		if rem == 0 {
			break
		}
	}
	frame := append([]byte{0x30}, remLen...)
	frame = append(frame, pub.Bytes()...)
	if _, err := conn.Write(frame); err != nil {
		return err
	}
	_, _ = conn.Write([]byte{0xe0, 0x00})
	return nil
}

// ---------------- 低功耗协议也要算占空比 ----------------

func loraAirtimeMs(sf, bw, cr, preamble, payload int) float64 {
	tsym := math.Pow(2, float64(sf)) / float64(bw) * 1000
	de := 0
	if sf >= 11 && bw == 125000 {
		de = 1
	}
	num := 8*payload - 4*sf + 28 + 16
	den := 4 * (sf - 2*de)
	symb := 8 + int(math.Max(math.Ceil(float64(num)/float64(den))*float64(cr+4), 0))
	return float64(preamble+4)*tsym + 0.25*tsym + float64(symb)*tsym
}

func main() {
	mode := flag.String("mode", "bridge", "bridge 正常桥接 / shadow 只解析不发布")
	broker := flag.String("broker", "127.0.0.1:1883", "MQTT broker 地址")
	flag.Parse()

	fmt.Printf("[69.1-shortrange] 协议网关启动 mode=%s broker=%s\n", *mode, *broker)
	published := 0
	pub := func(topic string, v any) {
		b, _ := json.Marshal(v)
		if *mode == "shadow" {
			fmt.Printf("  shadow 只记录不发布 topic=%s payload=%s\n", topic, b)
			return
		}
		if err := mqttPublish(*broker, topic, b); err != nil {
			fmt.Fprintf(os.Stderr, "  publish %s 失败: %v\n", topic, err)
			os.Exit(1)
		}
		published++
		fmt.Printf("  publish %-28s %s\n", topic, b)
	}

	// 1) BLE：一条真实 AD 结构（Flags + Complete Local Name + Manufacturer Specific Data）
	fmt.Println("== 1) BLE 广播：解析 AD 结构 ==")
	bleHex := "0201060a094c6f636b2d3130303105ff4c006401"
	bleBytes, _ := hex.DecodeString(bleHex)
	if adv, err := parseBLEAdv(bleBytes); err != nil {
		fmt.Printf("  ble 拒绝: %v\n", err)
	} else {
		fmt.Printf("  ble hex=%s → flags=%s name=%s company=%s battery=%d%% door=%d\n",
			bleHex, adv.Flags, adv.Name, adv.CompanyID, adv.Battery, adv.DoorState)
		pub("iot/ble/gw-01/adv", map[string]any{"proto": "ble", "adv": adv, "hex": bleHex})
	}
	badBLE := "0201069909"
	if bad, _ := hex.DecodeString(badBLE); true {
		if _, err := parseBLEAdv(bad); err != nil {
			fmt.Printf("  ble 失败路径 hex=%s → 拒绝: %v\n", badBLE, err)
		}
	}

	// 2) LoRaWAN：构造一条合法上行 → 解析并验 MIC → 桥接
	fmt.Println("== 2) LoRaWAN 1.0.x 上行：AES-CMAC 验 MIC + 解密载荷 ==")
	plain := []byte(`{"t":23.5,"door":1}`)
	frame := buildLoRaUplink(demoKeys, 7, plain)
	fmt.Printf("  frame=%s（%d B，明文 %s）\n", hex.EncodeToString(frame), len(frame), plain)
	if p, err := parseLoRaUplink(demoKeys, frame); err != nil {
		fmt.Printf("  lora 拒绝: %v\n", err)
	} else {
		fmt.Printf("  lora mhdr=%s dev=%s fcnt=%d fport=%d mic=%s valid=%v payload=%s\n",
			p.MHDR, p.DevAddr, p.FCnt, p.FPort, p.MIC, p.MICValid, p.Payload)
		pub("iot/lora/gw-01/up", map[string]any{"proto": "lorawan", "frame": p})
	}
	tampered := append([]byte(nil), frame...)
	tampered[10] ^= 0x01 // 改密文载荷一个 bit，MIC 必然对不上
	if _, err := parseLoRaUplink(demoKeys, tampered); err != nil {
		fmt.Printf("  lora 失败路径（载荷改 1 bit）→ 丢弃: %v\n", err)
		pub("iot/lora/gw-01/drop", map[string]any{"proto": "lorawan", "reason": "mic_mismatch",
			"frame": hex.EncodeToString(tampered)})
	}

	// 3) Zigbee：ZCL Report Attributes（Cluster 0x0402 温度，uint16 = 250 → 25.0℃）
	fmt.Println("== 3) Zigbee ZCL 报告帧：解析属性并桥接 ==")
	zHex := "182a0a000021fa00"
	zBytes, _ := hex.DecodeString(zHex)
	if z, err := parseZCLReport(zBytes, 0x0402); err != nil {
		fmt.Printf("  zigbee 拒绝: %v\n", err)
	} else {
		fmt.Printf("  zigbee hex=%s → fc=%s cluster=%s seq=%d cmd=%s attr=%s type=%s value=%d（温度 %.1f℃）\n",
			zHex, z.FrameControl, z.Cluster, z.Seq, z.Command, z.AttrID, z.DataType, z.Value, float64(z.Value)/10)
		pub("iot/zigbee/gw-01/report", map[string]any{"proto": "zigbee", "zcl": z, "hex": zHex})
	}

	// 4) LoRaWAN EU868 1% 占空比预算：每小时最多 36 秒空气时间
	fmt.Println("== 4) LoRaWAN 1% 占空比预算（EU868，SF7，20 B 载荷）==")
	toa := loraAirtimeMs(7, 125000, 1, 8, 20)
	budgetMs := 36000.0
	accepted, rejected := 0, 0
	used := 0.0
	for i := 0; i < 700; i++ {
		if used+toa <= budgetMs {
			used += toa
			accepted++
		} else {
			rejected++
		}
	}
	fmt.Printf("  单帧 ToA=%.1f ms，1 小时预算 %.0f ms → 700 次尝试放行 %d、拒绝 %d（用掉 %.1f s）\n",
		toa, budgetMs, accepted, rejected, used/1000)
	pub("iot/lora/gw-01/duty", map[string]any{"proto": "lorawan", "sf": 7, "toa_ms": math.Round(toa*10) / 10,
		"accepted": accepted, "rejected": rejected, "used_ms": math.Round(used*10) / 10, "budget_ms": budgetMs})

	fmt.Printf("网关结束：mode=%s published=%d\n", *mode, published)
}
