package p

func f() {
	for i := 0; i < 3; i++ {
		if i > 1 {
			defer x()
		}
	}
}
