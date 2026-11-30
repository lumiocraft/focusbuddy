//go:build !windows

package main

import "errors"

func run(scale float64, selftest bool) error {
	return errors.New("the desktop pets only run on Windows; use --export-gif or --export-sheet to preview them here")
}
