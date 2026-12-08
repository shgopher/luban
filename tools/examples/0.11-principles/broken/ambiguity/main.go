package main

import "fmt"

type Notifier struct{ ID int }

func (Notifier) Name() string { return "notifier" }

type Logger struct{ ID string }

func (Logger) Name() string { return "logger" }

type Service struct {
	Notifier
	Logger
}

func main() {
	var s Service
	fmt.Println(s.Name())
}
