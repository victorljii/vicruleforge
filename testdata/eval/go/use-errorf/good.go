package p

func f(id int) error {
	return fmt.Errorf("bad id %d", id)
}
