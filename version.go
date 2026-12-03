package main

//go:generate go run ./cmd/genwinres -version 0.8.0 -ico internal/brand/assets/icon.ico -out-amd64 rsrc_windows_amd64.syso -out-arm64 rsrc_windows_arm64.syso

// appVersion is stamped at release build time via:
// -ldflags "-X main.appVersion=0.8.0"
var appVersion = "0.8.0"

func appDisplayVersion() string {
	if appVersion == "" {
		return portalVersion
	}
	return portalVersion + " " + appVersion
}
