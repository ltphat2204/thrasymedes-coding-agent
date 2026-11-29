package modelroute

import "regexp"

var planRegistration = regexp.MustCompile(`^[a-f0-9]{64}$`)

// ChatGPTDefault binds the model to a specific registration, not to whatever
// account happens to be active when a new session starts.
type ChatGPTDefault struct {
	Endpoint string `yaml:"endpoint"`
	Account  string `yaml:"account"`
	Model    string `yaml:"model"`
}

func (r ChatGPTDefault) Valid() bool {
	return r.Endpoint == ChatGPTEndpoint && planRegistration.MatchString(r.Account) && DirectModel.MatchString(r.Model)
}
