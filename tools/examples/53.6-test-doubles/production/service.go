//go:build !refactor

package doubles

// Pay 是被测代码。注意 Save 之后紧接 Notify：mock 测试把这条调用链当契约断言。
func (s *Service) Pay(id, userID string) error {
	o, err := s.store.Get(id)
	if err != nil {
		return err
	}
	if o.Status == "paid" {
		return ErrAlreadyPaid
	}
	o.Status = "paid"
	if err := s.store.Save(o); err != nil {
		return err
	}
	return s.notifier.Notify(userID, "order paid: "+id)
}
