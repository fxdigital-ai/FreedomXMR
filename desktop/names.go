package main

import "runtime"

// monerodName is the file name of the bundled monerod next to our executable.
var monerodName = func() string {
	if runtime.GOOS == "windows" {
		return "monerod.exe"
	}
	return "monerod"
}()
