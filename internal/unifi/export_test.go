package unifi

// SetMaxPages lowers the pagination guard for a test and returns a restore func.
func SetMaxPages(n int) (restore func()) {
	old := maxPages
	maxPages = n
	return func() { maxPages = old }
}
