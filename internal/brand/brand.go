package brand

import (
	_ "embed"
	"strings"
	"sync"

	"github.com/egoist/mygo/ui"
)

// WordmarkFont is the family name of Then's display serif font
// (src/fonts.css: "Then Serif").
const WordmarkFont = "Then Serif"

//go:embed assets/then-logo.svg
var logoSVGBytes []byte

//go:embed assets/icon-256.png
var appIconPNGBytes []byte

//go:embed assets/ThenSerif-Oblique.woff
var thenSerifWOFFBytes []byte

var (
	parsedLogoSVG = sync.OnceValue(func() *ui.SVG {
		return ui.MustParseSVG(logoSVGBytes)
	})
	decodedWordmarkTTF = sync.OnceValues(func() ([]byte, error) {
		return decodeWOFF1(thenSerifWOFFBytes)
	})
	registerFontsOnce = sync.OnceValue(func() error {
		ttf, err := WordmarkTTF()
		if err != nil {
			return err
		}
		return ui.RegisterFont(ttf, WordmarkFont)
	})
)

// LogoSVG returns the parsed vector brand mark (then-logo.svg).
func LogoSVG() *ui.SVG {
	return parsedLogoSVG()
}

// LogoSVGBytes returns the raw SVG bytes inherited from Tauri Then.
func LogoSVGBytes() []byte {
	return logoSVGBytes
}

// AppIconPNG returns the 256x256 PNG application icon inherited from Tauri Then.
func AppIconPNG() []byte {
	return appIconPNGBytes
}

// WordmarkTTF returns ThenSerif-Oblique decoded from the embedded WOFF 1.0 file
// into an OpenType/TrueType SFNT font suitable for ui.RegisterFont.
func WordmarkTTF() ([]byte, error) {
	return decodedWordmarkTTF()
}

// RegisterFonts registers the embedded "Then Serif" display font with MyGo once.
func RegisterFonts() error {
	return registerFontsOnce()
}

// IsInternalFont reports whether family is an internal brand display font that
// should not be offered as a body or general UI font choice.
func IsInternalFont(family string) bool {
	return strings.EqualFold(strings.TrimSpace(family), WordmarkFont)
}
