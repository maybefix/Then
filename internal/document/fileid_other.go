//go:build !windows

package document

// FileID is empty outside Windows, as Then's stable_file_id is.
func FileID(string) string { return "" }
