package main
import "sync"
func main(){
	var mu sync.Mutex
	mu.Lock()
	var copyMu sync.Mutex
	copyMu = mu
	copyMu.Unlock()
}
