package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	releasesURL      = "https://github.com/maybefix/Then/releases"
	latestReleaseAPI = "https://api.github.com/repos/maybefix/Then/releases/latest"
)

var releaseVersionPattern = regexp.MustCompile(`^(0|[1-9][0-9]{0,8})\.(0|[1-9][0-9]{0,8})\.(0|[1-9][0-9]{0,8})$`)

func releaseVersionParts(version string) ([]int, error) {
	// The two interim releases preceded 0.8.1. Keep their historical order.
	switch version {
	case "0.8.01":
		return []int{0, 8, 0, 1}, nil
	case "0.8.02":
		return []int{0, 8, 0, 2}, nil
	}
	match := releaseVersionPattern.FindStringSubmatch(version)
	if match == nil {
		return nil, errors.New("invalid Then release version")
	}
	parts := make([]int, 4)
	for i := range 3 {
		parts[i], _ = strconv.Atoi(match[i+1])
	}
	return parts, nil
}

type releaseUpdate struct {
	version, page, installer string
}

func checkRelease(client *http.Client, endpoint, current string) (releaseUpdate, error) {
	currentVersion, err := releaseVersionParts(current)
	if err != nil {
		return releaseUpdate{}, err
	}
	req, err := http.NewRequest(http.MethodGet, endpoint, nil)
	if err != nil {
		return releaseUpdate{}, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	resp, err := client.Do(req)
	if err != nil {
		return releaseUpdate{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return releaseUpdate{}, fmt.Errorf("GitHub release request: HTTP %d", resp.StatusCode)
	}
	var release struct {
		Tag        string `json:"tag_name"`
		Draft      bool   `json:"draft"`
		Prerelease bool   `json:"prerelease"`
		Assets     []struct {
			Name  string `json:"name"`
			State string `json:"state"`
		} `json:"assets"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 2<<20)).Decode(&release); err != nil {
		return releaseUpdate{}, err
	}
	version, tagged := strings.CutPrefix(release.Tag, "v")
	latest, err := releaseVersionParts(version)
	if err != nil || !tagged || release.Draft || release.Prerelease {
		return releaseUpdate{}, errors.New("invalid published Then release")
	}
	if slices.Compare(latest, currentVersion) <= 0 {
		return releaseUpdate{}, nil
	}
	update := releaseUpdate{version: version, page: releasesURL + "/tag/" + release.Tag}
	installer := "Then-" + version + "-windows-amd64-setup.exe"
	for _, asset := range release.Assets {
		if asset.Name == installer && asset.State == "uploaded" {
			update.installer = releasesURL + "/download/" + release.Tag + "/" + installer
			break
		}
	}
	return update, nil
}

type updateCheck struct {
	busy    bool
	message string
	result  releaseUpdate
}

func (a *application) startUpdateCheck() {
	if a.updateCheck.busy {
		return
	}
	a.updateCheck = updateCheck{busy: true, message: "更新を確認しています…"}
	a.bumpModals()
	go func() {
		result, err := checkRelease(&http.Client{Timeout: 10 * time.Second}, latestReleaseAPI, appVersion)
		a.postFileResult(func() {
			message := "利用できる更新はありません。"
			switch {
			case err != nil:
				message = "更新を確認できませんでした。接続を確認して、もう一度お試しください。"
			case result.version != "":
				message = "Then " + result.version + " が公開されています。"
			}
			a.updateCheck = updateCheck{message: message, result: result}
			a.bumpModals()
		})
	}()
}

func (a *application) openUpdateLink(url string) {
	if err := mygo.Shell.OpenExternal(url); err != nil {
		a.showToast("リンクを開けませんでした")
	}
}

func (a *application) aboutSettings() {
	ui.Text(appDisplayVersion()).Style(s.FontSize(17), s.FontWeight(650))
	if isMSIXPackage() {
		ui.Text("Microsoft Store のライブラリで更新を確認できます。").Style(s.TextColor(s.Palette.TextMuted))
		ui.Button("Microsoft Store を開く").OnClick(func() { a.openUpdateLink("ms-windows-store://downloadsandupdates") })
		return
	}
	check := a.updateCheck
	ui.Row().Style(s.Gap(8)).Children(func() {
		ui.Button("更新を確認").Disabled(check.busy).OnClick(a.startUpdateCheck)
		page := releasesURL
		if check.result.page != "" {
			page = check.result.page
		}
		ui.Button("リリース情報を開く").OnClick(func() { a.openUpdateLink(page) })
	})
	if check.message != "" {
		ui.Text(check.message).Style(s.TextColor(s.Palette.TextMuted))
	}
	if runtime.GOOS == "windows" && (runtime.GOARCH == "amd64" || runtime.GOARCH == "arm64") && check.result.installer != "" {
		ui.Button("Windows セットアップをダウンロード").OnClick(func() { a.openUpdateLink(check.result.installer) })
		ui.Text("ダウンロード後、Then を終了してからセットアップを実行してください。").Style(s.TextColor(s.Palette.TextMuted))
	}
}
