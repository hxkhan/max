# The Max website

An [Astro](https://astro.build) site using [Starlight](https://starlight.astro.build). Its pages are the repository's own Markdown files: `nav.mjs` lists them, and `scripts/sync.mjs` copies them into `src/content/docs` before every build, turning links between them into links between pages. A link to a file that does not exist stops the build.

```bash
npm install
npm run dev      # http://localhost:4321/
npm run build    # writes dist/
```

- `nav.mjs`: the pages, their order, and the sections in the header.
- `content/`: pages written for the site, which have no place in `docs/`.
- `src/pages/index.astro`, `src/styles/home.css`: the landing page.
- `src/styles/theme.css`: colours and type.
- `src/routeData.ts`: shows only the current section in the side panel.

To add a page, write the Markdown file with a level 1 heading and name it in `nav.mjs`.

`.github/workflows/site.yml` publishes the site to GitHub Pages on every push to `main` that touches it.
