package errs

import "errors"

var (
	ErrAllergenName = errors.New("allergen name already exists")
	ErrAllergenUsed = errors.New("allergen is used by ingredients")
)
