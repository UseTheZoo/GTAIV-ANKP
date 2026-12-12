package main

import "os"

func isReparse(p string) bool       { return false }
func replaceFile(a, b string) error { return os.Rename(a, b) }
