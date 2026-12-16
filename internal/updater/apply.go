package updater

// ApplyRequest describes a downloaded update handed to the temporary updater process.
type ApplyRequest struct {
	ParentPID  int
	Version    string
	Mode       string
	Root       string
	InstallDir string
	AssetPath  string
	AssetName  string
	SHA256     string
}

// UpdateResult is consumed by the relaunched PHPanel process.
type UpdateResult struct {
	Version string `json:"version"`
	Success bool   `json:"success"`
	Error   string `json:"error,omitempty"`
	At      string `json:"at"`
}
