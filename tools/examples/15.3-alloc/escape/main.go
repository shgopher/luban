package main

type Point struct{ X, Y int64 }

var sink any

//go:noinline
func stack(p *Point) int64 { return p.X + p.Y }

//go:noinline
func heap() *Point { return &Point{1, 2} }

type DB struct{}

//go:noinline
func (DB) Find(dest any) { sink = dest }

//go:noinline
func orm(db DB, user *Point) { db.Find(user) }

func main() {
	a := Point{1, 2}
	_ = stack(&a)
	_ = heap()
	b := Point{3, 4}
	orm(DB{}, &b)
}
