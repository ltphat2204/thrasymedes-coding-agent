package session

// EnableLSP opts this invocation into agent-requested language queries. It does
// not persist authorization, enable standalone inspection, or expose LSP to Code
// Mode; broker task restrictions still govern the agent path.
func (s *Session) EnableLSP() error { return s.Tools.EnableTaskLSP() }
