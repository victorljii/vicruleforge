package p

func f(id int) error {
	return errors.New(fmt.Sprintf("bad id %d", id))
}
