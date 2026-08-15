# Web assets

`index.html` is the whole page: a static document that fetches
`/api/state` once a second and renders it in the browser, in
JavaScript. Go embeds the files the page links to and serves them at
`/`, so `index.html` reaches its assets through paths relative to the
site root. The embed pattern in `../assets.go` names each entry, so a
new asset has to be listed there to be served at all.

`app.css` is the Tailwind v4 source. The standalone binary builds it
at image build time, from `app/`:

```sh
tailwindcss --input web/app.css --output web/static/app.css --minify
```

`static/app.css` is committed, because `go:embed` needs it in the tree
for a plain `go build` outside Docker. Regenerating it means
committing it too, or the binary ships the stale stylesheet.

`static/fonts/` holds the latin subsets of Space Grotesk and IBM Plex
Mono, vendored so the page depends on no CDN.
`temporal-lockup.png` is Temporal's official horizontal lockup, the
light artwork for dark surfaces.
