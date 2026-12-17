package main

import (
	"errors"
	"fmt"
	"strings"
)

var ErrNotFound = errors.New("not found")

type Notifier interface {
	Notify(msg string) error
}

type EmailNotifier struct{ To string }

func (e EmailNotifier) Notify(msg string) error {
	if e.To == "" {
		return errors.New("empty recipient")
	}
	fmt.Printf("notify = email: %s -> %s\n", e.To, msg)
	return nil
}

type Number interface{ ~int | ~float64 }

func Sum[T Number](xs []T) T {
	var total T
	for _, x := range xs {
		total += x
	}
	return total
}

func FindUser(id int) error {
	if id != 1 {
		return fmt.Errorf("load user %d: %w", id, ErrNotFound)
	}
	return nil
}

func Normalize(s string) string { return strings.Join(strings.Fields(s), " ") }

func main() {
	fmt.Printf("sum ints = %d\n", Sum([]int{1, 2, 3, 4}))
	fmt.Printf("sum floats = %.1f\n", Sum([]float64{1.0, 2.5}))
	_ = EmailNotifier{To: "ops@example.com"}.Notify("order-1 created")
	if err := FindUser(2); errors.Is(err, ErrNotFound) {
		fmt.Printf("errors.Is = true; err = %v\n", err)
	}
	fmt.Printf("normalize = %q\n", Normalize("  go   web\twasm  "))
	fmt.Printf("platform = %s\n", platformNote)
}