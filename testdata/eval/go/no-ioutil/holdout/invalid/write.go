package p

func f() {
	_ = ioutil.WriteFile("a", nil, 0o644)
}
