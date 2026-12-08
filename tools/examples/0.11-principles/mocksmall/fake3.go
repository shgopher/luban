package mocksmall

import "context"

type Fake3 struct{ got *Order }

var _ OrderGetter = (*Fake3)(nil)

func (f *Fake3) Get(ctx context.Context, id string) (*Order, error) {
	return f.got, nil
}
