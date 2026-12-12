package main

import (
	"fmt"

	"example.com/luban/wire/gen"
	"google.golang.org/protobuf/proto"
)

func main() {
	for _, name := range []string{"Ada", ""} {
		payload, err := proto.Marshal(&gen.HelloRequest{Name: name})
		if err != nil {
			panic(err)
		}
		fmt.Printf("name=%q bytes=", name)
		for _, b := range payload {
			fmt.Printf("%02x ", b)
		}
		fmt.Printf("(%d bytes)\n", len(payload))

		var decoded gen.HelloRequest
		if err := proto.Unmarshal(payload, &decoded); err != nil {
			panic(err)
		}
		fmt.Printf("roundtrip=%q\n", decoded.GetName())
	}
}
