// Package project owns the read-only project metadata contract.
package project

type Package struct {
	Path    string   `json:"path"`
	Name    string   `json:"name,omitempty"`
	Scripts []string `json:"scripts,omitempty"`
}

type Project struct {
	Manager    string    `json:"manager,omitempty"`
	Lockfiles  []string  `json:"lockfiles,omitempty"`
	TypeScript []string  `json:"typescript_configs,omitempty"`
	Packages   []Package `json:"packages,omitempty"`
	Truncated  bool      `json:"truncated,omitempty"`
}
