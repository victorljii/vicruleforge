package p

func f(r io.Reader) {
	b, _ := io.ReadAll(r)
	_ = b
}
