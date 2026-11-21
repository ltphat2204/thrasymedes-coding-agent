package app

// EnableLSP is invocation-local; it does not write an authorization to the session.
func (s *Session) EnableLSP() error { return s.tools.EnableTaskLSP() }
