package main

import "thennative/internal/release"

//go:generate go run ./cmd/genwinres -ico internal/brand/assets/icon.ico -out-amd64 rsrc_windows_amd64.syso -out-arm64 rsrc_windows_arm64.syso

var appVersion = release.Version()

func appDisplayVersion() string {
	if appVersion == "" {
		return portalVersion
	}
	return portalVersion + " " + appVersion
}
