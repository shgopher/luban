package mocksmall

import "context"

type Fake1 struct{ got *Order }

var _ OrderGetter = (*Fake1)(nil)

func (f *Fake1) Get(ctx context.Context, id string) (*Order, error) {
	return f.got, nil
}
