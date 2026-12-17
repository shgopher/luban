package main

import (
	"fmt"

	_ "example.com/a"
	_ "example.com/b"
	_ "example.com/c"
)

func main() {
	fmt.Println("app built with MVS-selected modules")
}
