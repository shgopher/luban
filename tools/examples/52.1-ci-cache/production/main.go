package main

import (
	"fmt"

	"github.com/google/uuid"
)

func main() {
	fmt.Println("build ok", uuid.NewString())
}
