package utils

import (
	"errors"
	"fmt"
	"time"
)

func ValidateDateRange(from, to string) error {
	fromDate, err := time.Parse(time.DateOnly, from)
	if err != nil {
		return fmt.Errorf("invalid --from date %q: expected YYYY-MM-DD", from)
	}
	toDate, err := time.Parse(time.DateOnly, to)
	if err != nil {
		return fmt.Errorf("invalid --to date %q: expected YYYY-MM-DD", to)
	}
	if fromDate.After(toDate) {
		return errors.New("--from must not be after --to")
	}
	return nil
}
