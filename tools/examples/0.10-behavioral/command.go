package main

import "errors"

type Cmd struct {
	Name string
	Do   func() error
	Undo func() error
}

var (
	errFull  = errors.New("命令队列已满")
	errEmpty = errors.New("没有可撤销的命令")
)

// Queue 给撤销栈加上限：否则它会随会话无限长。
type Queue struct {
	cap  int
	done []Cmd
}

func NewQueue(capacity int) *Queue { return &Queue{cap: capacity} }

func (q *Queue) Do(c Cmd) error {
	if len(q.done) >= q.cap {
		return errFull
	}
	if err := c.Do(); err != nil {
		return err
	}
	q.done = append(q.done, c)
	return nil
}

func (q *Queue) UndoLast() (string, error) {
	if len(q.done) == 0 {
		return "", errEmpty
	}
	c := q.done[len(q.done)-1]
	if err := c.Undo(); err != nil {
		return "", err
	}
	q.done = q.done[:len(q.done)-1]
	return c.Name, nil
}

func (q *Queue) Len() int { return len(q.done) }
