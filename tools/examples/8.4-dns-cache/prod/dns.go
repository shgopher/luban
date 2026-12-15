package main

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/miekg/dns"
)

const (
	zone     = "luban.test."
	authAddr = "127.0.0.1:15353"
	cacheAddr = "127.0.0.1:15354"
	negTTL   = 15
)

type cached struct {
	msg   *dns.Msg
	until time.Time
}

var (
	mu    sync.Mutex
	store = map[string]cached{}
	upstream = &dns.Client{Net: "udp", Timeout: 2 * time.Second}
)

func readRecord(name string) (string, uint32, bool) {
	raw, err := os.ReadFile(os.Getenv("ZONE_FILE"))
	if err != nil {
		return "", 0, false
	}
	key := strings.TrimSuffix(name, "."+zone)
	for _, line := range strings.Split(string(raw), "\n") {
		fields := strings.Fields(line)
		if len(fields) == 3 && fields[0] == key {
			ttl, err := strconv.Atoi(fields[2])
			if err == nil {
				return fields[1], uint32(ttl), true
			}
		}
	}
	return "", 0, false
}

func authHandler(w dns.ResponseWriter, r *dns.Msg) {
	reply := new(dns.Msg)
	reply.SetReply(r)
	reply.Authoritative = true
	name := r.Question[0].Name
	if ip, ttl, ok := readRecord(name); ok {
		rr, err := dns.NewRR(fmt.Sprintf("%s %d IN A %s", name, ttl, ip))
		if err == nil {
			reply.Answer = append(reply.Answer, rr)
		}
	} else {
		reply.Rcode = dns.RcodeNameError
		soa, _ := dns.NewRR(fmt.Sprintf("%s %d IN SOA ns1.luban.test. hostmaster.luban.test. 1 3600 600 86400 %d", zone, negTTL, negTTL))
		reply.Ns = append(reply.Ns, soa)
	}
	_ = w.WriteMsg(reply)
}

func keyOf(r *dns.Msg) string {
	q := r.Question[0]
	return q.Name + "/" + dns.TypeToString[q.Qtype]
}

func writeWithRemaining(w dns.ResponseWriter, c cached, id uint16) {
	reply := c.msg.Copy()
	reply.Id = id
	left := uint32(time.Until(c.until)/time.Second) + 1
	for _, rr := range reply.Answer {
		rr.Header().Ttl = left
	}
	for _, rr := range reply.Ns {
		rr.Header().Ttl = left
	}
	_ = w.WriteMsg(reply)
}

func cacheHandler(w dns.ResponseWriter, r *dns.Msg) {
	key := keyOf(r)
	mu.Lock()
	hit, ok := store[key]
	mu.Unlock()
	if ok && time.Now().Before(hit.until) {
		fmt.Fprintf(os.Stderr, "HIT  %s remaining=%ds\n", key, int(time.Until(hit.until)/time.Second)+1)
		writeWithRemaining(w, hit, r.Id)
		return
	}

	query := new(dns.Msg)
	query.SetQuestion(r.Question[0].Name, r.Question[0].Qtype)
	query.RecursionDesired = true
	up, _, err := upstream.Exchange(query, authAddr)
	if err != nil {
		fmt.Fprintf(os.Stderr, "FAIL %s upstream=%v\n", key, err)
		reply := new(dns.Msg)
		reply.SetReply(r)
		reply.Rcode = dns.RcodeServerFailure
		_ = w.WriteMsg(reply)
		return
	}

	reply := new(dns.Msg)
	reply.SetReply(r)
	reply.RecursionAvailable = true
	reply.Rcode = up.Rcode
	reply.Answer = append(reply.Answer, up.Answer...)
	reply.Ns = append(reply.Ns, up.Ns...)
	ttl := uint32(negTTL)
	if len(up.Answer) > 0 {
		ttl = up.Answer[0].Header().Ttl
	} else if len(up.Ns) > 0 {
		ttl = up.Ns[0].Header().Ttl
	}
	mu.Lock()
	store[key] = cached{msg: reply.Copy(), until: time.Now().Add(time.Duration(ttl) * time.Second)}
	mu.Unlock()
	fmt.Fprintf(os.Stderr, "MISS %s ttl=%d\n", key, ttl)
	_ = w.WriteMsg(reply)
}

func main() {
	if len(os.Args) != 2 {
		panic("usage: dns84 auth|cache")
	}
	switch os.Args[1] {
	case "auth":
		dns.HandleFunc(zone, authHandler)
		fmt.Fprintf(os.Stderr, "auth listening on %s\n", authAddr)
		if err := (&dns.Server{Addr: authAddr, Net: "udp"}).ListenAndServe(); err != nil {
			panic(err)
		}
	case "cache":
		dns.HandleFunc(".", cacheHandler)
		fmt.Fprintf(os.Stderr, "cache listening on %s\n", cacheAddr)
		if err := (&dns.Server{Addr: cacheAddr, Net: "udp"}).ListenAndServe(); err != nil {
			panic(err)
		}
	default:
		panic("usage: dns84 auth|cache")
	}
}
