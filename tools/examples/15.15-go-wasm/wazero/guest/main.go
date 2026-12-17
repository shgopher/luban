package main

import (
	"fmt"
	"os"
	"strconv"
	"strings"
)

func main() {
	n, _ := strconv.Atoi(strings.TrimSpace(os.Args[1]))
	fmt.Printf("args=%v greeting=%s square=%d\n", os.Args[1:], os.Getenv("GREETING"), n*n)
}
