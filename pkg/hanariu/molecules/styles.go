package molecules

import (
	"embed"
	"io/fs"
	"strings"
)

// Styles holds the style.css of every molecule, keyed by "<component>/style.css".
//
//go:embed */style.css
var Styles embed.FS

// CSS returns the stylesheets of all molecules concatenated into one.
func CSS() string {
	var b strings.Builder
	files, _ := fs.Glob(Styles, "*/style.css")
	for _, f := range files {
		css, _ := Styles.ReadFile(f)
		b.WriteString("/* ")
		b.WriteString(f)
		b.WriteString(" */\n")
		b.Write(css)
		b.WriteString("\n")
	}
	return b.String()
}
