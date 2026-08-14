# Web assets

`index.html` is the whole page: a static `html/template` that
fetches `/api/state` once a second and renders from it. Go embeds
this directory, which is served at `/`, so `index.html` reaches its
assets through paths relative to the site root.

`app.css` is the Tailwind v4 source. The standalone binary builds it
at image build time:

```sh
tailwindcss -i app.css -o static/app.css --minify
```

`static/fonts/` holds the latin subsets of Space Grotesk and IBM Plex
Mono, vendored so the page depends on no CDN.
`temporal-lockup.png` is Temporal's official horizontal lockup, the
light artwork for dark surfaces.
