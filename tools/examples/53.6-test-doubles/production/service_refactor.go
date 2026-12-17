//go:build refactor

package doubles

// 重构版 Pay：行为完全一样（订单仍变 paid、通知仍精确一次），
// 只是内部多了 Get 的重复调用和一个私有日志方法。用它验证：
//   - fake 测试：仍绿（行为没变）
//   - mock 测试：变红（调用形状变了，预设的 EXPECT 不匹配）
func (s *Service) Pay(id, userID string) error {
	o, _ := s.store.Get(id) // 第一次 Get：拿到订单
	o, err := s.store.Get(id) // 重构后多读一次，行为无影响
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
