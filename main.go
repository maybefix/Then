package main

import "thennative/internal/app"

//go:generate go run ./cmd/genwinres -ico internal/brand/assets/icon.ico -out-amd64 rsrc_windows_amd64.syso -out-arm64 rsrc_windows_arm64.syso

func main() { app.Run() }
