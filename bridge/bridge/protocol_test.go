package main

import (
	"strings"
	"testing"
)

func TestProtocol(t *testing.T) {
	c, e := makeCommands(18, []byte("123456789"))
	if e != nil || len(c) != 3 || c[0].text != "home voice begin 18 cbf43926" || c[1].ack != "NOVA DYN DATA 9" {
		t.Fatal(c, e)
	}
	c, e = makeCommands(128000, make([]byte, 64000))
	if e != nil || len(c) != 2669 {
		t.Fatal(len(c), e)
	}
	for _, p := range c {
		if len(p.text) > 79 || len(strings.Fields(p.text)) > 7 {
			t.Fatal(p)
		}
	}
	if _, e = makeCommands(1, nil); e == nil {
		t.Fatal("length accepted")
	}
	if _, e = makeCommands(128001, make([]byte, 64001)); e == nil {
		t.Fatal("size accepted")
	}
}
