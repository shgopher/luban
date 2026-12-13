package trade

// 故意保留野生别名的巡检样本：不参与编译，只被 term-lint 当文本扫描。
func (s *Service) PlaceOrder(userID string, goodsID string) error {
	member := s.repo.FindUser(userID)
	acct := s.wallet.Load(member.AccountID)
	item := s.catalog.Get(goodsID)
	if item == nil {
		return ErrGoodsNotFound
	}
	return s.order.CreateOrder(member, item, acct)
}
