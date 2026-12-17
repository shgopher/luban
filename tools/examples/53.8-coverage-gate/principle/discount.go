package cover

import "errors"

func Discount(total int, member bool) (int, error) {
	if err := validate(total); err != nil {
		return 0, err
	}
	return apply(total, member), nil
}

func validate(total int) error {
	if total <= 0 {
		return errors.New("invalid total")
	}
	return nil
}

func apply(total int, member bool) int {
	switch {
	case member:
		return total * 90 / 100
	case total >= 10000:
		return total * 95 / 100
	default:
		return total
	}
}
