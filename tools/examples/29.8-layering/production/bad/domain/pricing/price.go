package pricing

import "example.com/layered/infra/repo"

func Discount(total int) int {
	return repo.Round(total)
}
