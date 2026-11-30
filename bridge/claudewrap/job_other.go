//go:build !windows

package main

import "os"

func bindChild(*os.Process) {}
