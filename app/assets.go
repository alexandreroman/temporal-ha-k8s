// Package app embeds the frontend's static assets so the binary ships alone.
//
// The declaration lives at the module root because an embed pattern cannot
// climb out of the directory holding it, and the assets are built into web/ by
// the image build.
package app

import "embed"

// Assets holds the web/ directory verbatim. Callers serve it through a sub
// filesystem rooted at web/, so a request path maps straight onto a file name.
//
//go:embed all:web
var Assets embed.FS
