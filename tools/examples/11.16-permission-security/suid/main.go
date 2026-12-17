package main
import ("fmt";"os")
func main(){ fmt.Printf("real=%d effective=%d\n", os.Getuid(), os.Geteuid()) }
