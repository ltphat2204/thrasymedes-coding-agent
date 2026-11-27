package session

type ReviewArtifact struct {
	Path string `json:"path"`
	Text string `json:"text"`
}

type ReviewInputs struct {
	SourceSession string           `json:"source_session"`
	SourceFinish  string           `json:"source_finish"`
	Patch         string           `json:"patch"`
	Acceptance    []string         `json:"acceptance_criteria,omitempty"`
	Spec          ReviewArtifact   `json:"spec"`
	Standards     []ReviewArtifact `json:"standards"`
	Verification  string           `json:"verification"`
	Checks        []HandoffCheck   `json:"checks,omitempty"`
	ParentChecks  []HandoffCheck   `json:"parent_historical_checks,omitempty"`
}

type ReviewFindings struct {
	SpecCompliance string `json:"spec_compliance"`
	CodeQuality    string `json:"code_quality"`
}

type ReviewReport struct {
	SessionID   string         `json:"session_id"`
	InputID     string         `json:"input_id"`
	Fingerprint string         `json:"input_fingerprint"`
	Advisory    bool           `json:"advisory"`
	Inputs      ReviewInputs   `json:"inputs"`
	Findings    ReviewFindings `json:"findings"`
}
