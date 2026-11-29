package main

import (
	"log"
	"os"
	"runtime"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"thennative/internal/document"
)

func main() {
	text, status := "", ""
	var file document.File
	opened := len(os.Args) > 1
	if opened {
		if body, read, err := document.Read(os.Args[1]); err == nil {
			text, file = body, read
		} else {
			status = "開けませんでした • " + err.Error()
		}
	}
	mygo.App.WhenReady(func() {
		a := &application{
			settings: defaultWritingSettings(), theme: "システム",
			fonts: []string{defaultFontLabel}, showOpenDialog: mygo.Dialog.Open,
			statePath: defaultStatePath(), libraryGate: true,
			defaultLibraryParent: func() string {
				dir, _ := mygo.App.Path(mygo.PathDocuments)
				return dir
			},
			revealFolder: mygo.Shell.ShowItemInFolder, autosaveDelay: autosaveDelay,
		}
		a.recovery = openRecovery(defaultRecoveryRoot(), time.Now())
		if a.recovery != nil {
			a.recoveryItems = a.recovery.scan()
		}
		for _, f := range ui.FontFamilies() {
			a.fonts = append(a.fonts, f.Name)
		}
		a.postFileResult = func(apply func()) { a.window.Update(apply) }
		state, err := loadAppState(a.statePath)
		a.state = state
		a.addTab(text, file)
		a.status = status
		if err != nil {
			a.status = "起動時の状態を読み込めませんでした • " + err.Error()
		}
		// A manuscript passed on the command line opens directly.
		a.applyStartupState()
		if !opened {
			a.startPortal()
		}
		options := mygo.WindowOptions{
			Title: "Then Native", Width: 960, Height: 680, MinWidth: 480, MinHeight: 420,
			Content: ui.View(a.view),
		}
		if runtime.GOOS == "darwin" {
			mygo.App.SetMenu(mygo.NewMenu([]*mygo.MenuItem{{Role: mygo.RoleAppMenu}, {Role: mygo.RoleEditMenu}}))
		} else {
			mygo.App.SetMenu(nil)
		}
		if runtime.GOOS == "windows" {
			options.TitleBarStyle = mygo.TitleBarHidden
			options.TitleBarHeight = 36
		}
		a.window = mygo.NewWindow(options)
		a.window.OnClose(a.onClose)
		a.wake = func(d time.Duration) { time.AfterFunc(d, a.window.Invalidate) }
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
