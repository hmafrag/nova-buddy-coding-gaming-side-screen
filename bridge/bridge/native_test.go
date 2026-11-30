package main

import "testing"

func TestNativeClip(t *testing.T) {
	for _, x := range []struct{ l, k, w string }{{"en", "test", "en_test"}, {"da", "codex:success", "da_codex_success"}, {"en", "temp:both", "en_temp_both"}, {"da", "gaming:end", "da_gaming_end"}} {
		got, e := nativeClipID(x.l, x.k)
		if e != nil || got != x.w {
			t.Fatal(got, e)
		}
	}
	if _, e := nativeClipID("en", "bad key"); e == nil {
		t.Fatal("accepted unknown")
	}
	if _, e := nativeClipID("xx", "test"); e == nil {
		t.Fatal("accepted language")
	}
}
