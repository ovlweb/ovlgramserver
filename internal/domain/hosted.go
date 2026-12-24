package domain

type HostedBotStatus struct {
	BundleAccess string `json:"bundleAccess"`
	Bundled      bool   `json:"bundled"`
	Runtime      string `json:"runtime"`
	Python       bool   `json:"python"`
	Node         bool   `json:"node"`
	Run          bool   `json:"run"`
	Executable   bool   `json:"executable"`
	Access       string `json:"access"`
	Quota        int    `json:"quota"`
	Mini         bool   `json:"mini"`
	Available    bool   `json:"available"`
	Code         string `json:"code,omitempty"`
	Stars        int64  `json:"stars"`
	GRAM         int64  `json:"gram"`
}
