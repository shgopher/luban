package mockbig

import "context"

// Fake2 只用到 Get，其余 9 个方法是噪音。
type Fake2 struct{ got *Order }

var _ OrderRepo = (*Fake2)(nil)

func (f *Fake2) Get(ctx context.Context, id string) (*Order, error) {
	return f.got, nil
}
func (f *Fake2) List(ctx context.Context, userID string) ([]*Order, error) {
	return nil, nil
}
func (f *Fake2) Create(ctx context.Context, o *Order) error {
	return nil
}
func (f *Fake2) Update(ctx context.Context, o *Order) error {
	return nil
}
func (f *Fake2) Delete(ctx context.Context, id string) error {
	return nil
}
func (f *Fake2) Archive(ctx context.Context, id string) error {
	return nil
}
func (f *Fake2) Restore(ctx context.Context, id string) error {
	return nil
}
func (f *Fake2) Count(ctx context.Context, userID string) (int, error) {
	return 0, nil
}
func (f *Fake2) BatchGet(ctx context.Context, ids []string) ([]*Order, error) {
	return nil, nil
}
func (f *Fake2) Export(ctx context.Context, userID string) ([]byte, error) {
	return nil, nil
}
