package mocksmall

import "context"

type Fake2 struct{ got *Order }

var _ OrderGetter = (*Fake2)(nil)

func (f *Fake2) Get(ctx context.Context, id string) (*Order, error) {
	return f.got, nil
}
