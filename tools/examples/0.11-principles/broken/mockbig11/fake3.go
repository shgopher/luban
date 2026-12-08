package mockbig

import "context"

// Fake3 只用到 Get，其余 9 个方法是噪音。
type Fake3 struct{ got *Order }

var _ OrderRepo = (*Fake3)(nil)

func (f *Fake3) Get(ctx context.Context, id string) (*Order, error) {
	return f.got, nil
}
func (f *Fake3) List(ctx context.Context, userID string) ([]*Order, error) {
	return nil, nil
}
func (f *Fake3) Create(ctx context.Context, o *Order) error {
	return nil
}
func (f *Fake3) Update(ctx context.Context, o *Order) error {
	return nil
}
func (f *Fake3) Delete(ctx context.Context, id string) error {
	return nil
}
func (f *Fake3) Archive(ctx context.Context, id string) error {
	return nil
}
func (f *Fake3) Restore(ctx context.Context, id string) error {
	return nil
}
func (f *Fake3) Count(ctx context.Context, userID string) (int, error) {
	return 0, nil
}
func (f *Fake3) BatchGet(ctx context.Context, ids []string) ([]*Order, error) {
	return nil, nil
}
func (f *Fake3) Export(ctx context.Context, userID string) ([]byte, error) {
	return nil, nil
}
