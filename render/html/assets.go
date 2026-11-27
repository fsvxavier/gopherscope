// File assets.go embeds the page templates, the catalogs, the stylesheet and the script, so the page loads nothing
// from outside (ADR-0009). It is the only file of the package that marks static text as trusted for html/template.

package html

import (
	"embed"
	"html/template"
)

//go:embed templates/*.tmpl
var templatesFS embed.FS

//go:embed i18n/*.json
var i18nFS embed.FS

//go:embed assets/style.css
var styleText string

//go:embed assets/app.js
var appText string

// staticFuncs returns the template functions that write the embedded stylesheet and script. Their content is
// trusted because it is part of the binary, not data from the profile.
func staticFuncs() template.FuncMap {
	return template.FuncMap{
		"css": func() template.CSS { return template.CSS(styleText) },
		"js":  func() template.JS { return template.JS(appText) },
	}
}
