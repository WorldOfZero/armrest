// Package web builds the web app: one HTML page with the CSS and the
// script inline, so the first frame needs one request ([[ui#Speed]]).
package web

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"strings"
)

//go:embed static
var static embed.FS

// App is the built web app.
type App struct {
	// Version is a hash of the files. It changes with each change.
	Version string
	Page    []byte
	PageGz  []byte
	// Lite is the lite page (lite.html), for old browsers such as
	// Internet Explorer on Windows Phone. It has no service worker.
	Lite   []byte
	LiteGz []byte
	SW     []byte
	Files  map[string][]byte // other static files, by path
}

func read(name string) string {
	b, err := static.ReadFile("static/" + name)
	if err != nil {
		panic(err)
	}
	return string(b)
}

// Build builds the app.
func Build() *App {
	css, js, page, icons := read("app.css"), read("app.js"), read("index.html"), read("icons.js")
	lcss, ljs, lite := read("lite.css"), read("lite.js"), read("lite.html")
	h := sha256.Sum256([]byte(css + js + page + icons + read("sw.js") + lcss + ljs + lite))
	v := hex.EncodeToString(h[:6])
	page = strings.NewReplacer("{{VERSION}}", v, "{{CSS}}", css, "{{ICONS}}", icons, "{{JS}}", js).Replace(page)
	lite = strings.NewReplacer("{{VERSION}}", v, "{{CSS}}", lcss, "{{ICONS}}", icons, "{{JS}}", ljs).Replace(lite)
	a := &App{
		Version: v,
		Page:    []byte(page),
		Lite:    []byte(lite),
		SW:      []byte(strings.ReplaceAll(read("sw.js"), "{{VERSION}}", v)),
		Files: map[string][]byte{
			"/manifest.webmanifest": []byte(read("manifest.webmanifest")),
			"/icon.svg":             []byte(read("icon.svg")),
			// PNG icons: Chrome on Android needs them to install the app as
			// a WebAPK, which opens links (and NFC tags) to the remote.
			"/icon-192.png": []byte(read("icon-192.png")),
			"/icon-512.png": []byte(read("icon-512.png")),
			// Selawik, the open font of Microsoft with the metrics of Segoe
			// UI (SIL Open Font License, fonts/LICENSE.txt).
			"/fonts/selawik-light.woff2":    []byte(read("fonts/selawik-light.woff2")),
			"/fonts/selawik-regular.woff2":  []byte(read("fonts/selawik-regular.woff2")),
			"/fonts/selawik-semibold.woff2": []byte(read("fonts/selawik-semibold.woff2")),
			"/fonts/LICENSE.txt":            []byte(read("fonts/LICENSE.txt")),
		},
	}
	a.PageGz, a.LiteGz = gz(a.Page), gz(a.Lite)
	return a
}

func gz(b []byte) []byte {
	var buf bytes.Buffer
	zw, _ := gzip.NewWriterLevel(&buf, gzip.BestCompression)
	zw.Write(b)
	zw.Close()
	return buf.Bytes()
}
