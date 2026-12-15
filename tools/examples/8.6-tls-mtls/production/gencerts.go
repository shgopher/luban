package main

// 生成一套固定日期、固定序列号的证书链，供 openssl s_server / s_client 真握手使用。
// 日期写死是为了两端（本机与远程）拿到逐字相同的 PEM；不取系统时间、不编造回显。

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"os"
	"path/filepath"
	"time"
)

var (
	notBefore = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	leafAfter = time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)
	oldAfter  = time.Date(2021, 1, 1, 0, 0, 0, 0, time.UTC)
	caAfter   = time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC)
)

func writePEM(dir, name string, der []byte) {
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), 0644); err != nil {
		panic(err)
	}
}

func key() *ecdsa.PrivateKey {
	k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		panic(err)
	}
	return k
}

func sign(tmpl, parent *x509.Certificate, pub interface{}, parentKey *ecdsa.PrivateKey) []byte {
	der, err := x509.CreateCertificate(rand.Reader, tmpl, parent, pub, parentKey)
	if err != nil {
		panic(err)
	}
	return der
}

func main() {
	dir := "."
	if len(os.Args) > 1 {
		dir = os.Args[1]
	}

	rootKey := key()
	rootTmpl := &x509.Certificate{
		SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "Luban Test Root CA"},
		NotBefore: notBefore, NotAfter: caAfter, IsCA: true, MaxPathLen: 2,
		KeyUsage: x509.KeyUsageCertSign | x509.KeyUsageCRLSign,
		BasicConstraintsValid: true,
	}
	rootDER := sign(rootTmpl, rootTmpl, &rootKey.PublicKey, rootKey)
	root, _ := x509.ParseCertificate(rootDER)
	writePEM(dir, "root.crt", rootDER)

	interKey := key()
	interTmpl := &x509.Certificate{
		SerialNumber: big.NewInt(2), Subject: pkix.Name{CommonName: "Luban Test Intermediate CA"},
		NotBefore: notBefore, NotAfter: caAfter, IsCA: true, MaxPathLen: 1,
		KeyUsage: x509.KeyUsageCertSign | x509.KeyUsageCRLSign,
		BasicConstraintsValid: true,
	}
	interDER := sign(interTmpl, root, &interKey.PublicKey, rootKey)
	inter, _ := x509.ParseCertificate(interDER)
	writePEM(dir, "intermediate.crt", interDER)

	leafKey := key()
	leafTmpl := &x509.Certificate{
		SerialNumber: big.NewInt(3), Subject: pkix.Name{CommonName: "api.example.test"},
		DNSNames: []string{"api.example.test"}, NotBefore: notBefore, NotAfter: leafAfter,
		KeyUsage: x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment,
		ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	leafDER := sign(leafTmpl, inter, &leafKey.PublicKey, interKey)
	writePEM(dir, "leaf.crt", leafDER)
	os.WriteFile(filepath.Join(dir, "leaf.key"), pem.EncodeToMemory(&pem.Block{
		Type: "EC PRIVATE KEY", Bytes: mustMarshal(leafKey),
	}), 0600)

	oldKey := key()
	oldTmpl := &x509.Certificate{
		SerialNumber: big.NewInt(4), Subject: pkix.Name{CommonName: "api.example.test"},
		DNSNames: []string{"api.example.test"}, NotBefore: time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC), NotAfter: oldAfter,
		KeyUsage: x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment,
		ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	oldDER := sign(oldTmpl, inter, &oldKey.PublicKey, interKey)
	writePEM(dir, "expired.crt", oldDER)
	os.WriteFile(filepath.Join(dir, "expired.key"), pem.EncodeToMemory(&pem.Block{
		Type: "EC PRIVATE KEY", Bytes: mustMarshal(oldKey),
	}), 0600)

	clientKey := key()
	clientTmpl := &x509.Certificate{
		SerialNumber: big.NewInt(5), Subject: pkix.Name{CommonName: "order-service"},
		NotBefore: notBefore, NotAfter: leafAfter,
		KeyUsage: x509.KeyUsageDigitalSignature,
		ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth},
	}
	clientDER := sign(clientTmpl, inter, &clientKey.PublicKey, interKey)
	writePEM(dir, "client.crt", clientDER)
	os.WriteFile(filepath.Join(dir, "client.key"), pem.EncodeToMemory(&pem.Block{
		Type: "EC PRIVATE KEY", Bytes: mustMarshal(clientKey),
	}), 0600)

	// fullchain = 叶 + 中间；leafonly 只有叶；expiredchain = 过期叶 + 中间。
	os.WriteFile(filepath.Join(dir, "fullchain.pem"), append(append([]byte{}, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: leafDER})...), pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: interDER})...), 0644)
	os.WriteFile(filepath.Join(dir, "leafonly.pem"), pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: leafDER}), 0644)
	os.WriteFile(filepath.Join(dir, "expiredchain.pem"), append(append([]byte{}, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: oldDER})...), pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: interDER})...), 0644)

	// 客户端私钥用于 mTLS 场景。
	os.WriteFile(filepath.Join(dir, "intermediate.key"), pem.EncodeToMemory(&pem.Block{
		Type: "EC PRIVATE KEY", Bytes: mustMarshal(interKey),
	}), 0600)
}

func mustMarshal(k *ecdsa.PrivateKey) []byte {
	der, err := x509.MarshalECPrivateKey(k)
	if err != nil {
		panic(err)
	}
	return der
}
