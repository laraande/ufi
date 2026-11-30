package unifi

// SetMaxPages lowers the pagination guard for a test and returns a restore func.
func SetMaxPages(n int) (restore func()) {
	old := maxPages
	maxPages = n
	return func() { maxPages = old }
}

// SetMaxBody lowers the response size cap for a test and returns a restore func.
func SetMaxBody(n int64) (restore func()) {
	old := maxBody
	maxBody = n
	return func() { maxBody = old }
}

// Truncate exposes truncate for tests.
var Truncate = truncate

// ExplainNetwork exposes explainNetwork for tests.
var ExplainNetwork = explainNetwork
