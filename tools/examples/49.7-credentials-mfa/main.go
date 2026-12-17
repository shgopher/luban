package main

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/base32"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"time"

	"golang.org/x/crypto/argon2"
	"golang.org/x/crypto/bcrypt"
	"golang.org/x/crypto/pbkdf2"
)

func b64u(b []byte) string { return base64.RawURLEncoding.EncodeToString(b) }

func main() {
	fmt.Println("=== 密码与凭证存储：Argon2id / bcrypt / PBKDF2 ===")

	// ---------- Argon2id ----------
	password := "S3cret-Passw0rd!"
	argonSalt := make([]byte, 16)
	rand.Read(argonSalt)
	start := time.Now()
	argonHash := argon2.IDKey([]byte(password), argonSalt, 2, 19456, 1, 32) // t=2, m=19MiB, p=1, 32 bytes
	argonDur := time.Since(start)
	argonEncoded := fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s",
		argon2.Version, 19456, 2, 1, base64.RawStdEncoding.EncodeToString(argonSalt), base64.RawStdEncoding.EncodeToString(argonHash))
	fmt.Printf("[argon2id] encoded=%s\n", argonEncoded)
	fmt.Printf("[argon2id] hash_time=%v verify(correct)=%v verify(wrong)=%v\n", argonDur,
		verifyArgon2(password, argonSalt, argonHash), verifyArgon2("wrong", argonSalt, argonHash))
	tampered := append([]byte(nil), argonHash...)
	tampered[0] ^= 0xff
	fmt.Printf("[argon2id] tampered_hash_rejected=%v\n", !verifyArgon2(password, argonSalt, tampered))

	// ---------- bcrypt ----------
	start = time.Now()
	bcCost10, _ := bcrypt.GenerateFromPassword([]byte(password), 10)
	dur10 := time.Since(start)
	start = time.Now()
	bcCost12, _ := bcrypt.GenerateFromPassword([]byte(password), 12)
	dur12 := time.Since(start)
	fmt.Printf("[bcrypt] cost=10 encoded=%s hash_time=%v\n", bcCost10, dur10)
	fmt.Printf("[bcrypt] cost=12 encoded=%s hash_time=%v\n", bcCost12, dur12)
	fmt.Printf("[bcrypt] verify(cost10 correct)=%v verify(wrong)=%v\n",
		bcrypt.CompareHashAndPassword(bcCost10, []byte(password)) == nil,
		bcrypt.CompareHashAndPassword(bcCost10, []byte("wrong")) == nil)
	fmt.Printf("[bcrypt] format: $2a$10$<22 字符盐+31 字符哈希> total_len=%d\n", len(bcCost10))

	// ---------- PBKDF2 ----------
	pbkSalt := make([]byte, 16)
	rand.Read(pbkSalt)
	start = time.Now()
	pbk := pbkdf2.Key([]byte(password), pbkSalt, 600000, 32, sha256.New)
	fmt.Printf("[pbkdf2-sha256] iterations=600000 salt=%s derived=%s time=%v\n",
		b64u(pbkSalt), b64u(pbk), time.Since(start))

	// ---------- TOTP / RFC 6238 ----------
	fmt.Println("\n=== TOTP：RFC 6238 向量与窗口校验 ===")
	secret := []byte("12345678901234567890") // RFC 6238 测试密钥
	b32 := base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(secret)
	fmt.Printf("secret_base32=%s\n", b32)
	for _, tc := range []struct {
		t    int64
		want string
	}{
		{59, "94287082"}, {1111111109, "07081804"}, {1111111111, "14050471"},
		{1234567890, "89005924"}, {2000000000, "69279037"},
	} {
		got := totp(secret, tc.t, 8)
		fmt.Printf("T=%d code=%s match=%v\n", tc.t, got, got == tc.want)
	}
	now := time.Now().Unix()
	nowCode := totp(secret, now, 6)
	fmt.Printf("now_step=%d now_code=%s\n", now/30, nowCode)
	fmt.Printf("otpauth_uri=%s\n", fmt.Sprintf("otpauth://totp/luban:alice@shop.example.com?secret=%s&issuer=luban&digits=6&period=30", b32))
	fmt.Printf("verify(now)=%v verify(prev_step_with_window=1)=%v verify(two_steps_ago_with_window=1)=%v verify(wrong)=%v\n",
		verifyTOTP(secret, nowCode, now, 6, 0),
		verifyTOTP(secret, totp(secret, now-30, 6), now, 6, 1),
		verifyTOTP(secret, totp(secret, now-60, 6), now, 6, 1),
		verifyTOTP(secret, "000000", now, 6, 1))

	// ---------- WebAuthn assertion (simplified) ----------
	fmt.Println("\n=== WebAuthn / Passkey 断言验签（ECDSA P-256 仿真） ===")
	demoPasskeyAssertion()
}

func verifyArgon2(pw string, salt, hash []byte) bool {
	h := argon2.IDKey([]byte(pw), salt, 2, 19456, 1, uint32(len(hash)))
	if len(h) != len(hash) {
		return false
	}
	var diff byte
	for i := range h {
		diff |= h[i] ^ hash[i]
	}
	return diff == 0
}

func totp(secret []byte, t int64, digits int) string {
	counter := uint64(t / 30)
	var buf [8]byte
	binary.BigEndian.PutUint64(buf[:], counter)
	mac := hmac.New(sha1.New, secret)
	mac.Write(buf[:])
	sum := mac.Sum(nil)
	off := sum[len(sum)-1] & 0x0f
	code := (uint32(sum[off]&0x7f) << 24) | (uint32(sum[off+1]) << 16) | (uint32(sum[off+2]) << 8) | uint32(sum[off+3])
	mod := uint32(1)
	for i := 0; i < digits; i++ {
		mod *= 10
	}
	return fmt.Sprintf("%0*d", digits, code%mod)
}

func verifyTOTP(secret []byte, code string, now int64, digits, window int) bool {
	if len(code) != digits {
		return false
	}
	for i := -window; i <= window; i++ {
		want := totp(secret, now+int64(i*30), digits)
		if hmac.Equal([]byte(want), []byte(code)) {
			return true
		}
	}
	return false
}

func demoPasskeyAssertion() {
	// 注册时：认证器生成 P-256 密钥对，私钥留在认证器，公钥和 signCount 交给服务端保存。
	priv, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	const rpID = "shop.example.com"
	const origin = "https://shop.example.com"
	rpIDHash := sha256.Sum256([]byte(rpID))
	challenge := make([]byte, 32)
	rand.Read(challenge)
	credID := make([]byte, 16)
	rand.Read(credID)

	// 登录时：服务端下发 challenge，客户端组装 clientDataJSON，认证器签名。
	clientData := fmt.Sprintf(`{"type":"webauthn.get","challenge":"%s","origin":"%s","crossOrigin":false}`,
		b64u(challenge), origin)
	signCount := uint32(1)
	var flags byte = 0x01 | 0x04 // UP（用户在场）| UV（用户验证），这里仅演示 UP 位
	authData := append(append([]byte{}, rpIDHash[:]...), flags)
	var sc [4]byte
	binary.BigEndian.PutUint32(sc[:], signCount)
	authData = append(authData, sc[:]...)
	cdHash := sha256.Sum256([]byte(clientData))
	signed := append(append([]byte{}, authData...), cdHash[:]...)
	digest := sha256.Sum256(signed)
	sig, _ := ecdsa.SignASN1(rand.Reader, priv, digest[:])

	verify := func(sig []byte, authData []byte, clientData string, rp string, ch []byte) bool {
		h := sha256.Sum256([]byte(rp))
		if !equal(h[:], authData[:32]) {
			return false
		}
		if authData[32]&0x01 == 0 {
			return false
		}
		// 校验 clientData 里的 challenge / origin / type
		var cd struct {
			Type      string `json:"type"`
			Challenge string `json:"challenge"`
			Origin    string `json:"origin"`
		}
		if err := jsonUnmarshal([]byte(clientData), &cd); err != nil {
			return false
		}
		if cd.Type != "webauthn.get" || cd.Challenge != b64u(ch) || cd.Origin != origin {
			return false
		}
		cdh := sha256.Sum256([]byte(clientData))
		data := append(append([]byte{}, authData...), cdh[:]...)
		dg := sha256.Sum256(data)
		return ecdsa.VerifyASN1(&priv.PublicKey, dg[:], sig)
	}
	fmt.Printf("rpId=%s rpIdHash=%s credId=%s signCount=%d\n", rpID, b64u(rpIDHash[:]), b64u(credID), signCount)
	fmt.Printf("clientDataJSON=%s\n", clientData)
	fmt.Printf("verify(valid)=%v\n", verify(sig, authData, clientData, rpID, challenge))
	fmt.Printf("verify(wrong_challenge)=%v\n", verify(sig, authData, clientData, rpID, append([]byte{0}, challenge[1:]...)))
	fmt.Printf("verify(wrong_origin)=%v\n", verify(sig, authData, fmt.Sprintf(`{"type":"webauthn.get","challenge":"%s","origin":"https://evil.example.com","crossOrigin":false}`, b64u(challenge)), rpID, challenge))
	fmt.Printf("verify(wrong_rpId)=%v\n", verify(sig, authData, clientData, "evil.example.com", challenge))
	badAuth := append([]byte{}, authData...)
	badAuth[35] = 2 // signCount 被篡改
	fmt.Printf("verify(tampered_signCount)=%v\n", verify(sig, badAuth, clientData, rpID, challenge))
}

func equal(a, b []byte) bool {
	if len(a) != len(b) {
		return false
	}
	var d byte
	for i := range a {
		d |= a[i] ^ b[i]
	}
	return d == 0
}

func jsonUnmarshal(b []byte, v any) error { return json.Unmarshal(b, v) }
