//go:build !windows

package document

import "errors"

// sendToSystemTrash is not implemented here yet; the app trash is used.
func sendToSystemTrash(string) error { return errors.New("system trash is not available") }
