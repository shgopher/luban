package main
import ("sync";"time")
func main(){
	var a, b sync.Mutex
	var wg sync.WaitGroup
	wg.Add(2)
	go func(){ defer wg.Done(); a.Lock(); time.Sleep(50*time.Millisecond); b.Lock(); b.Unlock(); a.Unlock() }()
	go func(){ defer wg.Done(); b.Lock(); time.Sleep(50*time.Millisecond); a.Lock(); a.Unlock(); b.Unlock() }()
	wg.Wait()
}
