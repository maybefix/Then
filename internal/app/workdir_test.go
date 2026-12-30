package app

import "os"

// Keep shared testdata, example builds and relative screenshot paths rooted
// at the module directory, as they were before the app package moved.
func init() {
	if err := os.Chdir("../.."); err != nil {
		panic(err)
	}
}
