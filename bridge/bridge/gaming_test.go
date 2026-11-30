package main

import (
	"strings"
	"testing"
)

func TestPresentedFPS(t *testing.T) {
	s := "Application,ProcessID,SwapChainAddress,MsBetweenPresents\n" + "game.exe,8,a,10\ngame.exe,8,a,10\ngame.exe,8,a,10\ngame.exe,8,b,1\ngame.exe,9,a,1\ngame.exe,8,a,NaN\n"
	v, e := presentedFPS(strings.NewReader(s), 8)
	if e != nil || v != 100 {
		t.Fatal(v, e)
	}
}
func TestFPSMissing(t *testing.T) {
	for _, s := range []string{"", "ProcessID,SwapChainAddress,MsBetweenPresents\n8,a,10\n8,a,0\n8,a,Inf\n", "foo,bar\n1,2\n"} {
		if v, e := presentedFPS(strings.NewReader(s), 8); e == nil || v != -1 {
			t.Fatal(v, e)
		}
	}
}
func TestFPSVariable(t *testing.T) {
	s := "ProcessID,SwapChainAddress,MsBetweenPresents\n8,a,10\n8,a,20\n8,a,30\n"
	v, e := presentedFPS(strings.NewReader(s), 8)
	if e != nil || v != 50 {
		t.Fatal(v, e)
	}
}

func TestFPSLowerCaseHeader(t *testing.T) {
	s := "\ufeffApplication,ProcessID,SwapChainAddress,msBetweenPresents\nfoo,8,a,10\nfoo,8,a,10\nfoo,8,a,10\n"
	if v, e := presentedFPS(strings.NewReader(s), 8); v != 100 || e != nil {
		t.Fatal(v, e)
	}
}
func TestFPSMixedCase(t *testing.T) {
	s := "processid,SWAPCHAINADDRESS,MSBETWEENPRESENTS\n8,a,20\n8,a,20\n8,a,20\n"
	if v, e := presentedFPS(strings.NewReader(s), 8); v != 50 || e != nil {
		t.Fatal(v, e)
	}
}
