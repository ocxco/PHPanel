package updater

const (
	RepoOwner             = "ocxco"
	RepoName              = "PHPanel"
	RepoURL               = "https://github.com/ocxco/PHPanel"
	ReleasesURL           = RepoURL + "/releases"
	defaultAPIURL         = "https://api.github.com/repos/ocxco/PHPanel/releases/latest"
	defaultDownloadPrefix = "https://github.com/ocxco/PHPanel/releases/download/"
)

const (
	ModeInstalled   = "installed"
	ModePortable    = "portable"
	ModeDevelopment = "development"
)

// Status is the application-update state shown in Preferences > About.
type Status struct {
	CurrentVersion  string `json:"currentVersion"`
	LatestVersion   string `json:"latestVersion,omitempty"`
	State           string `json:"state"`
	Mode            string `json:"mode"`
	UpdateAvailable bool   `json:"updateAvailable"`
	InstallReady    bool   `json:"installReady"`
	CanInstall      bool   `json:"canInstall"`
	ReleaseTitle    string `json:"releaseTitle,omitempty"`
	ReleaseNotes    string `json:"releaseNotes,omitempty"`
	ReleaseURL      string `json:"releaseUrl,omitempty"`
	PublishedAt     string `json:"publishedAt,omitempty"`
	AssetName       string `json:"assetName,omitempty"`
	Downloaded      int64  `json:"downloaded"`
	Total           int64  `json:"total"`
	CheckedAt       string `json:"checkedAt,omitempty"`
	Error           string `json:"error,omitempty"`
}
