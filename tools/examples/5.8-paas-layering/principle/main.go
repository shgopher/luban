package main

import "fmt"

type event struct {
	name  string
	want  int
	state string
}

func main() {
	observed := 1
	events := []event{
		{"traffic_up", 3, "Run"},
		{"instance_down", 3, "Failed"},
	}
	fmt.Println("flow: edge -> lifecycle -> controller -> capability")
	for _, e := range events {
		fmt.Printf("edge event=%s\n", e.name)
		if e.name == "instance_down" {
			observed--
			fmt.Printf("capability drift observed=%d\n", observed)
		}
		fmt.Printf("lifecycle target=%d status=%s observed=%d\n", e.want, e.state, observed)
		for observed < e.want {
			observed++
			fmt.Printf("controller step observed=%d target=%d\n", observed, e.want)
		}
		fmt.Printf("capability ready=%d\n", observed)
	}
	fmt.Println("result converged")
}
