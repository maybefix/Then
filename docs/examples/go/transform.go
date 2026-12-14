//go:build ignore

package main

import "strings"

// Transform converts the selection without editing the manuscript.
func Transform(text string) string {
	return strings.ToUpper(text)
}
