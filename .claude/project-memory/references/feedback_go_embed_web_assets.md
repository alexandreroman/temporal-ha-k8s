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
`app`, `//go:embed all:web`. `internal/web` then roots a sub
filesystem at `web/` with `fs.Sub`, so a request path maps
straight onto a file name and no Go file is ever served.

Two consequences:

- `app/web/.gitkeep` must exist. `go build` fails when the
  embedded directory is empty.
- `app/web/static/app.css` is committed. Tailwind regenerates
  it during the image build, but `go:embed` needs the file
  present at build time, so a contributor running plain
  `go build` outside Docker needs it in the tree.

The `all:` prefix means assets can be added under `app/web/`
without editing any Go file.

**Why:** the embed constraint is invisible until the build
fails, and the failure message points at the pattern rather
than at the rule behind it.

**How to apply:** add web assets under `app/web/`, and leave
the embed declaration where it is. Serving assets from a
different directory means moving the declaration to that
directory's parent, not adding `..` to the pattern.
