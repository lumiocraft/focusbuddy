package main

import "testing"

func TestCheckScale(t *testing.T) {
	for _, v := range []float64{0, 0.6, 1, 1.4} {
		if err := checkScale(v); err != nil {
			t.Errorf("scale %v rejected: %v", v, err)
		}
	}
	for _, v := range []float64{-1, 0.1, 0.59, 1.41, 9} {
		if err := checkScale(v); err == nil {
			t.Errorf("scale %v accepted", v)
		}
	}
}
