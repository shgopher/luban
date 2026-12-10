package cache

import (
	"sync"
	"testing"
	"time"

	"github.com/dgraph-io/ristretto"
	pb "github.com/marmotedu/api/proto/apiserver/v1"
)

// TestGetSecretSerializesWithReaders proves that the read path takes the
// exclusive lock: while another reader holds RLock, GetSecret still blocks.
func TestGetSecretSerializesWithReaders(t *testing.T) {
	cfg := &ristretto.Config{NumCounters: 1e6, MaxCost: 1 << 30, BufferItems: 64}
	secrets, err := ristretto.NewCache(cfg)
	if err != nil {
		t.Fatal(err)
	}
	policies, err := ristretto.NewCache(cfg)
	if err != nil {
		t.Fatal(err)
	}
	c := &Cache{lock: new(sync.RWMutex), secrets: secrets, policies: policies}

	secrets.Set("kid", &pb.SecretInfo{SecretId: "kid"}, 1)
	secrets.Wait()

	c.lock.RLock()
	go func() {
		time.Sleep(300 * time.Millisecond)
		c.lock.RUnlock()
	}()

	start := time.Now()
	if _, err := c.GetSecret("kid"); err != nil {
		t.Fatal(err)
	}
	elapsed := time.Since(start)
	if elapsed < 200*time.Millisecond {
		t.Fatalf("GetSecret returned after %v while another RLock was held; expected exclusive Lock to block", elapsed)
	}
	t.Logf("GetSecret blocked %v behind another reader's RLock: read path uses Lock(), not RLock()", elapsed)
}
