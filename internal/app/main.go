package app

import (
	"log"
	"os"
	"runtime"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"thennative/internal/brand"
	"thennative/internal/document"
)

func init() {
	if err := brand.RegisterFonts(); err != nil {
		log.Printf("brand font registration failed: %v", err)
	}
}

// Run starts Then or handles a helper process invocation.
func Run() {
	if len(os.Args) == 2 && os.Args[1] == "--prepare-pdf" {
		referencePDFPool()
		return
	}
	if pluginChild() {
		return
	}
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
		go referencePDFPool() // Compile in the background before the first PDF is requested.
		if runtime.GOOS != "windows" {
			if err := mygo.App.Dock.SetIcon(brand.AppIconPNG()); err != nil {
				log.Printf("app icon setup failed: %v", err)
			}
		}
		registerExportProtocol()
		a := &application{
			settings: defaultWritingSettings(), theme: "システム",
			fonts: []string{defaultFontLabel}, showOpenDialog: mygo.Dialog.Open, showSaveDialog: mygo.Dialog.Save,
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
			if brand.IsInternalFont(f.Name) {
				continue
			}
			a.fonts = append(a.fonts, f.Name)
		}
		a.postFileResult = func(apply func()) {
			a.window.Update(func() {
				apply()
				a.bumpAll()
			})
		}
		state, err := loadAppState(a.statePath)
		a.state = state
		if a.statePath != "" {
			mygo.App.SetWindowStateStore(mainWindowStore(a.statePath))
		}
		a.addTab(text, file)
		a.status = status
		if err != nil {
			a.status = "起動時の状態を読み込めませんでした • " + err.Error()
		}
		// A manuscript passed on the command line opens directly.
		a.applyStartupState()
		a.initNativePlugins()
		if !opened {
			a.startPortal()
		}
		options := mygo.WindowOptions{
			StateKey: "main",
			Title:    "Then", Width: 960, Height: 680, MinWidth: 480, MinHeight: 420,
			Content: ui.View(func() { ui.Current().SetMenuPresentation(ui.PopoverMenus); a.view() }),
		}
		if runtime.GOOS == "darwin" {
			mygo.App.SetMenu(mygo.NewMenu([]*mygo.MenuItem{{Role: mygo.RoleAppMenu}, {Role: mygo.RoleEditMenu}}))
		} else {
			mygo.App.SetMenu(nil)
		}
		if runtime.GOOS == "windows" {
			options.TitleBarStyle = mygo.TitleBarHidden
			options.TitleBarHeight = 36
			// Windows shows a material only in a window created with one:
			// the Fluent (Mica) and Acrylic themes set theirs, and the other
			// themes remove it (syncWindowMaterial).
			options.Vibrancy = mygo.VibrancyMica
		}
		a.window = mygo.NewWindow(options)
		// On Windows, rsrc_windows_*.syso embeds the multi-size icon.ico (16..256px) as
		// RT_GROUP_ICON ID 1, which MyGo loads into WNDCLASSEX via LoadIconW. Calling
		// SetIcon with a 256px PNG overwrites it via CreateIconFromResourceEx, whose
		// GDI downscaling produces jagged taskbar icons at 32px/40px.
		if runtime.GOOS != "windows" {
			_ = a.window.SetIcon(brand.AppIconPNG())
		}
		a.window.OnClose(a.onClose)
		a.window.OnClosed(func() {
			a.destroyPluginRuntime()
			if detached := a.home.detachedBoard; detached != nil {
				detached.window.Close()
			}
		})
		a.wake = func(d time.Duration) {
			time.AfterFunc(d, func() {
				a.window.Update(a.onWake)
			})
		}
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
