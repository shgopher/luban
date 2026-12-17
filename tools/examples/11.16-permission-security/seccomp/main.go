package main
import ("fmt";"syscall")
func main(){
	_, _, e := syscall.Syscall(syscall.SYS_KEYCTL, 0, 0, 0)
	fmt.Printf("keyctl_err=%v\n", e)
}
