package mockbig

import "context"

// Fake1 只用到 Get，其余 9 个方法是噪音。
type Fake1 struct{ got *Order }

var _ OrderRepo = (*Fake1)(nil)

func (f *Fake1) Get(ctx context.Context, id string) (*Order, error) {
	return f.got, nil
}
func (f *Fake1) List(ctx context.Context, userID string) ([]*Order, error) {
	return nil, nil
}
func (f *Fake1) Create(ctx context.Context, o *Order) error {
	return nil
}
func (f *Fake1) Update(ctx context.Context, o *Order) error {
	return nil
}
func (f *Fake1) Delete(ctx context.Context, id string) error {
	return nil
}
func (f *Fake1) Archive(ctx context.Context, id string) error {
	return nil
}
func (f *Fake1) Restore(ctx context.Context, id string) error {
	return nil
}
func (f *Fake1) Count(ctx context.Context, userID string) (int, error) {
	return 0, nil
}
func (f *Fake1) BatchGet(ctx context.Context, ids []string) ([]*Order, error) {
	return nil, nil
}
func (f *Fake1) Export(ctx context.Context, userID string) ([]byte, error) {
	return nil, nil
}
