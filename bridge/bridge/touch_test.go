package main

import "testing"

func TestTouchEvent(t *testing.T) {
	for _, v := range []struct {
		s  string
		n  int
		ok bool
	}{
		{"home buddyui poll 0\r\nNOVA TOUCH EVENT 1\r\nnsh> ", 1, true},
		{"NOVA TOUCH EVENT 0\n", 0, true}, {"NOVA TOUCH EVENT 4\n", 4, true},
		{"NOVA TOUCH EVENT 5\n", 5, true}, {"NOVA TOUCH EVENT 6\n", 0, false}, {"NOVA TOUCH EVENT 01\n", 0, false},
		{"NOVA TOUCH EVENT 2", 0, false}, {"echo NOVA TOUCH EVENT 3\n", 0, false},
		{"NOVA TOUCH EVENT 1 extra\n", 0, false}, {"", 0, false},
	} {
		n, ok := touchEvent(v.s)
		if ok != v.ok || ok && n != v.n {
			t.Errorf("%q: %d %v", v.s, n, ok)
		}
	}
}
