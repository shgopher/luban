package main

// 生产版：用 Go 标准库 crypto/ed25519 跑真实签名消息。
// 它把正文的核心论点变成可验的回显：
//   1) 没有私钥的叛徒伪造消息 → Verify 失败，签名确实“防伪造”；
//   2) 拿到合法私钥的叛徒签假消息 → Verify 成功（签名是真的），
//      所以签名不能替代 3f+1副本 + 2f+1 quorum 的多数约束。
// 密钥由固定种子派生（ed25519.NewKeyFromSeed），输出可逐字复现。

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
)

const (
	attack = "ATTACK"
	retreat = "RETREAT"
)

// keyFrom 用固定种子派生一把 ed25519 密钥，保证跨机器逐字一致。
func keyFrom(name string) (ed25519.PublicKey, ed25519.PrivateKey) {
	seed := sha256.Sum256([]byte("luban-22.6-fixed-seed/" + name))
	priv := ed25519.NewKeyFromSeed(seed[:])
	return priv.Public().(ed25519.PublicKey), priv
}

func sigHex(sig []byte) string {
	h := hex.EncodeToString(sig)
	if len(h) > 16 {
		h = h[:16] + "…"
	}
	return h
}

func pubHex(pub ed25519.PublicKey) string {
	h := hex.EncodeToString(pub)
	if len(h) > 16 {
		h = h[:16] + "…"
	}
	return h
}

// checkVerify 打印一次真实验签并回传结果。
func checkVerify(who string, pub ed25519.PublicKey, msg []byte, sig []byte) bool {
	ok := ed25519.Verify(pub, msg, sig)
	fmt.Printf("  %s 验签：%v（消息=%s，签名=%s）\n", who, ok, string(msg), sigHex(sig))
	return ok
}

// scenarioSign 场景 A：指挥官签名，忠诚下属逐个验证。
func scenarioSign() {
	fmt.Println("=== 场景 A：指挥官用真私钥签名，忠诚下属逐个验证 ===")
	commPub, commPriv := keyFrom("commander")
	msg := []byte(attack)
	sig := ed25519.Sign(commPriv, msg) // 真实私钥签名
	fmt.Printf("  指挥官公钥：%s；签名：%s\n", pubHex(commPub), sigHex(sig))

	valid := 0
	for i := 1; i <= 3; i++ {
		if checkVerify(fmt.Sprintf("下属%d", i), commPub, msg, sig) {
			valid++
		}
	}
	fmt.Printf("  验签通过 %d/3 → 决策：%s\n\n", valid, map[bool]string{true: attack, false: retreat}[valid == 3])
}

// scenarioForge 场景 B：叛徒没有私钥，伪造指挥官的消息。
func scenarioForge() {
	fmt.Println("=== 场景 B：叛徒没有私钥，伪造“RETREAT”冒充指挥官 ===")
	commPub, _ := keyFrom("commander")
	_, traitorPriv := keyFrom("traitor") // 叛徒自己的密钥，不是指挥官的
	msg := []byte(retreat)
	forged := ed25519.Sign(traitorPriv, msg) // 用错误的私钥签
	fmt.Printf("  叛徒拿自己的私钥签：%s（冒充指挥官）\n", sigHex(forged))
	fmt.Printf("  指挥官真实公钥：%s\n", pubHex(commPub))
	ok := checkVerify("忠诚下属", commPub, msg, forged)
	if ok {
		fmt.Print("  ✗ 不该通过——伪造被接受\n")
		return
	}
	fmt.Print("  ✓ 验签失败，伪造被拒：这就是“签名防伪造”\n")
}

// scenarioLeak 场景 C：叛徒拿到合法私钥，签假消息也能过验签。
func scenarioLeak() int {
	fmt.Println("=== 场景 C：叛徒拿到指挥官私钥，签“RETREAT” ===")
	commPub, commPriv := keyFrom("commander")
	msg := []byte(retreat)
	// 攻击者用的是“合法”私钥——与指挥官公钥配对
	leakedSig := ed25519.Sign(commPriv, msg)
	fmt.Printf("  泄露的合法私钥签名：%s\n", sigHex(leakedSig))
	fmt.Printf("  指挥官公钥：%s\n", pubHex(commPub))
	ok := checkVerify("忠诚下属", commPub, msg, leakedSig)
	if !ok {
		fmt.Print("  ✗ 验签该通过却没通过\n")
		return 3
	}
	fmt.Println("  → 验签通过，但消息是叛徒伪造的：签名只证明“持钥人签过”，不证明“内容为真”。")
	fmt.Println("  → 于是必须再叠一层：3f+1 副本 + 2f+1 quorum，让持钥叛徒也凑不出两个相交的多数。")
	for _, f := range []int{1, 2} {
		n, q := 3*f+1, 2*f+1
		fmt.Printf("  f=%d：n=%d，q=%d，两个 quorum 交集下界 2q-n=%d（≥1 个诚实）\n", f, n, q, 2*q-n)
	}
	fmt.Println()
	return 0
}

// scenarioTamper 场景 D：签名消息中途被改一个字节，验签失败。
func scenarioTamper() int {
	fmt.Println("=== 场景 D：签名消息在链路上被篡改（失败路径） ===")
	commPub, commPriv := keyFrom("commander")
	msg := []byte(attack)
	sig := ed25519.Sign(commPriv, msg)
	tampered := []byte(retreat)
	fmt.Printf("  原始签名：%s（消息=%s）\n", sigHex(sig), string(msg))
	fmt.Printf("  链路上消息被改成：%s\n", string(tampered))
	ok := ed25519.Verify(commPub, tampered, sig)
	fmt.Printf("  忠诚下属验签：%v\n", ok)
	if ok {
		fmt.Print("  ✗ 篡改竟通过\n")
		return 4
	}
	fmt.Print("  ✓ 验签失败，篡改被拒（真实 ed25519 拒签）\n")
	return 0
}

// scenarioDryRun 可退：只算不落库，打印“若提交会怎样”而不产生副作用。
// 真实系统里提交是写库 / 广播，这里用一行 “DRY-RUN 不落库” 代替，触发条件由调用方决定。
func scenarioDryRun() {
	fmt.Println("=== 可退：dry-run 只验签、只算决策，不落库、不广播 ===")
	commPub, commPriv := keyFrom("commander")
	msg := []byte(attack)
	sig := ed25519.Sign(commPriv, msg)
	ok := checkVerify("dry-run 验签", commPub, msg, sig)
	fmt.Printf("  若非 dry-run 且验签通过，本节点将提交决策=%s\n", attack)
	fmt.Printf("  DRY-RUN：不落库、不广播；验签=%v，无任何副作用\n\n", ok)
}

// scenarioBadKey 场景 E：拿错公钥验证（失败路径）。
func scenarioBadKey() int {
	fmt.Println("=== 场景 E：拿错公钥验证（失败路径） ===")
	_, commPriv := keyFrom("commander")
	otherPub, _ := keyFrom("traitor")
	msg := []byte(attack)
	sig := ed25519.Sign(commPriv, msg)
	ok := checkVerify("用叛徒公钥验指挥官签名", otherPub, msg, sig)
	if ok {
		fmt.Print("  ✗ 错公钥竟通过\n")
		return 5
	}
	fmt.Print("  ✓ 验签失败：验签必须用签名者的公钥\n")
	return 0
}

func main() {
	mode := "all"
	if len(os.Args) > 1 {
		mode = os.Args[1]
	}

	switch mode {
	case "sign":
		scenarioSign()
	case "forge":
		scenarioForge()
	case "leak":
		os.Exit(scenarioLeak())
	case "tamper":
		os.Exit(scenarioTamper())
	case "badkey":
		os.Exit(scenarioBadKey())
	case "dryrun":
		scenarioDryRun()
	case "all", "":
		scenarioSign()
		scenarioForge()
		rc := scenarioLeak()
		if rc != 0 {
			os.Exit(rc)
		}
		rc = scenarioTamper()
		if rc != 0 {
			os.Exit(rc)
		}
		rc = scenarioBadKey()
		if rc != 0 {
			os.Exit(rc)
		}
	default:
		fmt.Fprintf(os.Stderr, "未知模式：%s（可选 sign/forge/leak/tamper/badkey/dryrun/all）\n", mode)
		os.Exit(2)
	}
}
