package errs

import "errors"

var (
	ErrIngredientName    = errors.New("ingredient name already exists")
	ErrIngredientUsed    = errors.New("ingredient is used by dishes")
	ErrUnknownAllergen   = errors.New("allergen does not exist")
	ErrUnknownIngredient = errors.New("ingredient does not exist")
)
