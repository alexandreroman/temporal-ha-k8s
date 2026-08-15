---
name: The web assets are embedded from the module root
description: >-
  A go:embed pattern cannot climb out of its directory, so
  app/assets.go embeds app/web/
type: feedback
---

# The web assets are embedded from the module root

A `go:embed` pattern cannot contain `..`, so a file under
`app/internal/web/` cannot embed `app/web/`. The declaration
lives at the module root instead: `app/assets.go`, package
`app`. `internal/web` then roots a sub
filesystem at `web/` with `fs.Sub`, so a request path maps
straight onto a file name and no Go file is ever served.

Two consequences:

- `app/web/` always holds `index.html`, so the pattern
  always matches. `go build` fails on an embedded directory
  that no file matches.
- `app/web/static/app.css` is committed. Tailwind regenerates
  it during the image build, but `go:embed` needs the file
  present at build time, so a contributor running plain
  `go build` outside Docker needs it in the tree.

The pattern is an explicit allowlist of what the page
requests, so the binary ships nothing the page never asks
for. An asset added outside `app/web/static/` therefore has
to be named in `app/assets.go` to be served at all.

**Why:** the embed constraint is invisible until the build
fails, and the failure message points at the pattern rather
than at the rule behind it.

**How to apply:** add web assets under `app/web/`, and leave
the embed declaration where it is. Serving assets from a
different directory means moving the declaration to that
directory's parent, not adding `..` to the pattern.
