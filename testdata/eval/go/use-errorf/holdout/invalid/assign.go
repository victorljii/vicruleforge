package p

func f(a string, b error) error {
	err := errors.New(fmt.Sprintf("%s: %v", a, b))
	return err
}
