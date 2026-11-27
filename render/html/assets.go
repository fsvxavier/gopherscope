// File assets.go embeds the page templates, the catalogs, the stylesheet and the script, so the page loads nothing
// from outside (ADR-0009). It is the only file of the package that marks static text as trusted for html/template.

package html

import (
	"crypto/sha256"
	"embed"
	"encoding/base64"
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

var (
	scriptSource = digestSource(appText)
	styleSource  = digestSource(styleText)
)

// ScriptSource returns the CSP source that admits the inline script of the page: 'sha256-' and the base64 digest of the
// script's exact bytes, so a changed byte changes the hash and the browser refuses the script (RFC-0009 §5 R6).
func ScriptSource() string { return scriptSource }

// StyleSource returns the CSP source that admits the inline style element of the page, by the same digest rule as ScriptSource.
func StyleSource() string { return styleSource }

// digestSource returns the CSP hash source of s: the SHA-256 of its bytes, in base64, between single quotes.
func digestSource(s string) string {
	sum := sha256.Sum256([]byte(s))
	return "'sha256-" + base64.StdEncoding.EncodeToString(sum[:]) + "'"
}
