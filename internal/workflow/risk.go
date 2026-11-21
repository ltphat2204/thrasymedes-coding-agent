package workflow

import "strings"

// SensitiveEditReason classifies paths, never file contents or credentials.
func SensitiveEditReason(path string) string {
	path = strings.ToLower(path)
	if strings.HasPrefix(path, ".github/workflows/") {
		return "an edit targets deployment automation"
	}
	for _, part := range word.FindAllString(path, -1) {
		switch part {
		case "auth", "authentication", "authorization", "credentials", "credential", "secrets", "secret", "env":
			return "an edit targets an authentication or configuration path"
		case "migration", "migrations", "production", "payments":
			return "an edit targets a production-sensitive path"
		}
	}
	return ""
}
