package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"
)

type device struct {
	UserCode string
	ClientID string
	State    string // pending / approved / denied / consumed
	Expires  time.Time
}

var (
	mu          sync.Mutex
	tokens      = map[string]time.Time{}
	devices     = map[string]*device{}
	clients     = map[string]string{"billing-service": "s3cret"}
	accessTTL   = 300 * time.Second
	deviceTTL   = 600 * time.Second
	deviceGrant = "urn:ietf:params:oauth:grant-type:device_code"
)

func randHex(n int) string { b := make([]byte, n); rand.Read(b); return hex.EncodeToString(b) }

func jsonResp(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

func issueToken(clientID string) map[string]any {
	tok := "tok_" + randHex(12)
	mu.Lock()
	tokens[tok] = time.Now().Add(accessTTL)
	mu.Unlock()
	return map[string]any{"access_token": tok, "token_type": "Bearer", "expires_in": 300, "scope": "orders:read", "client_id": clientID}
}

func tokenHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		jsonResp(w, 405, map[string]any{"error": "invalid_request"})
		return
	}
	r.ParseForm()
	grant := r.Form.Get("grant_type")
	switch grant {
	case "client_credentials":
		cid, sec, ok := r.BasicAuth()
		if !ok {
			cid, sec = r.Form.Get("client_id"), r.Form.Get("client_secret")
		}
		if want, exists := clients[cid]; !exists || want != sec {
			w.Header().Set("WWW-Authenticate", `Basic realm="oauth2"`)
			jsonResp(w, 401, map[string]any{"error": "invalid_client", "error_description": "client authentication failed"})
			return
		}
		jsonResp(w, 200, issueToken(cid))
	case deviceGrant:
		dc := r.Form.Get("device_code")
		cid := r.Form.Get("client_id")
		mu.Lock()
		d, ok := devices[dc]
		var state string
		if ok {
			if d.ClientID != cid {
				ok = false
			} else if time.Now().After(d.Expires) {
				state = "expired_token"
			} else {
				state = d.State
			}
		}
		mu.Unlock()
		if !ok {
			jsonResp(w, 400, map[string]any{"error": "invalid_grant"})
			return
		}
		switch state {
		case "pending":
			jsonResp(w, 400, map[string]any{"error": "authorization_pending"})
		case "denied":
			jsonResp(w, 400, map[string]any{"error": "access_denied"})
		case "expired_token":
			jsonResp(w, 400, map[string]any{"error": "expired_token"})
		case "approved":
			mu.Lock()
			d.State = "consumed"
			mu.Unlock()
			jsonResp(w, 200, issueToken(cid))
		default:
			jsonResp(w, 400, map[string]any{"error": "invalid_grant"})
		}
	default:
		jsonResp(w, 400, map[string]any{"error": "unsupported_grant_type"})
	}
}

func deviceAuthHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		jsonResp(w, 405, map[string]any{"error": "invalid_request"})
		return
	}
	r.ParseForm()
	cid := r.Form.Get("client_id")
	if _, ok := clients[cid]; !ok {
		jsonResp(w, 401, map[string]any{"error": "invalid_client"})
		return
	}
	dc := "dev_" + randHex(16)
	ucRaw := strings.ToUpper(randHex(4))
	uc := ucRaw[:4] + "-" + ucRaw[4:]
	mu.Lock()
	devices[dc] = &device{UserCode: uc, ClientID: cid, State: "pending", Expires: time.Now().Add(deviceTTL)}
	mu.Unlock()
	jsonResp(w, 200, map[string]any{
		"device_code":               dc,
		"user_code":                 uc,
		"verification_uri":          "http://127.0.0.1:18090/activate",
		"verification_uri_complete": "http://127.0.0.1:18090/activate?user_code=" + uc,
		"expires_in":                600,
		"interval":                  2,
	})
}

func activateHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		jsonResp(w, 405, map[string]any{"error": "invalid_request"})
		return
	}
	r.ParseForm()
	uc := r.Form.Get("user_code")
	action := r.Form.Get("action")
	mu.Lock()
	defer mu.Unlock()
	for _, d := range devices {
		if d.UserCode == uc && d.State == "pending" {
			if action == "deny" {
				d.State = "denied"
			} else {
				d.State = "approved"
			}
			jsonResp(w, 200, map[string]any{"user_code": uc, "status": d.State})
			return
		}
	}
	jsonResp(w, 404, map[string]any{"error": "unknown_user_code"})
}

func protectedHandler(w http.ResponseWriter, r *http.Request) {
	h := r.Header.Get("Authorization")
	if !strings.HasPrefix(h, "Bearer ") {
		jsonResp(w, 401, map[string]any{"error": "invalid_token"})
		return
	}
	tok := strings.TrimPrefix(h, "Bearer ")
	mu.Lock()
	exp, ok := tokens[tok]
	mu.Unlock()
	if !ok || time.Now().After(exp) {
		jsonResp(w, 401, map[string]any{"error": "invalid_token"})
		return
	}
	jsonResp(w, 200, map[string]any{"sub": "billing-service", "scope": "orders:read", "message": "protected resource ok"})
}

func main() {
	http.HandleFunc("/token", tokenHandler)
	http.HandleFunc("/device_authorization", deviceAuthHandler)
	http.HandleFunc("/activate", activateHandler)
	http.HandleFunc("/protected", protectedHandler)
	fmt.Println("oauth demo listening on 127.0.0.1:18090")
	http.ListenAndServe("127.0.0.1:18090", nil)
}
