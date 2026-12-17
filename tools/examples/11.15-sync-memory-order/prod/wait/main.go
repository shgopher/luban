package main
import ("fmt";"sync";"time")
func main(){
	var mu sync.Mutex
	mu.Lock()
	go func(){ time.Sleep(5*time.Second); mu.Unlock() }()
	fmt.Println("locking")
	mu.Lock()
	fmt.Println("acquired")
}
