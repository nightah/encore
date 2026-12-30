package library

// offlineError is a pass in which every kind failed because the backend was unreachable. It holds the first of those errors, as the rest say the same.
type offlineError struct{ error }

func (e offlineError) Unwrap() error { return e.error }
