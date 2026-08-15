// Package app embeds the frontend's static assets so the binary ships alone.
//
// The declaration lives at the module root because an embed pattern cannot
// climb out of the directory holding it, and the assets are built into web/ by
// the image build.
package app

import "embed"

// Assets holds the page and the files it links to: index.html, the Temporal
// lockup and everything under web/static (the built stylesheet, the favicon and
// the woff2 subsets its @font-face rules point at). Callers serve it through a
// sub filesystem rooted at web/, so a request path maps straight onto a file
// name.
//
// The pattern names each entry instead of taking the directory whole, because
// the served tree and the shipped binary are the same set: web/app.css is a
// Tailwind input and web/README.md is documentation, and neither is reachable
// from the page. A new asset has to be listed here to be served at all.
//
//go:embed web/index.html web/temporal-lockup.png web/static
var Assets embed.FS
