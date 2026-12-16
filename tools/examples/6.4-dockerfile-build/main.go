package main

import (
	"fmt"
	"os"

	"github.com/google/uuid"
)

func main() {
	seed := uuid.NewSHA1(uuid.NameSpaceOID, []byte("luban64")).String()
	fmt.Printf("6.4 hello uid=%d seed=%s\n", os.Getuid(), seed)
}
