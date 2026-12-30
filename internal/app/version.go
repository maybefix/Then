package app

import "thennative/internal/release"

var appVersion = release.Version()

func appDisplayVersion() string {
	if appVersion == "" {
		return portalVersion
	}
	return portalVersion + " " + appVersion
}
