// @ts-check
import { defineConfig } from 'astro/config';
import starlight from '@astrojs/starlight';
import mermaid from 'astro-mermaid';
import { repoURL, sidebar } from './nav.mjs';

// The site is served from the root of https://max.hxkhan.dev/, the custom domain of
// the repository's GitHub Pages. Links inside pages are relative, so only `site`
// (and a `base`, if it moves under a path) change if it moves.
export default defineConfig({
  site: 'https://max.hxkhan.dev',
  trailingSlash: 'always',
  integrations: [
    mermaid({ theme: 'neutral', autoTheme: true }),
    starlight({
      title: 'Max',
      description: 'A WebAssembly runtime for Go that compiles to native code. No cgo.',
      logo: { src: './src/assets/logo.svg' },
      favicon: '/favicon.svg',
      // The image a link to the site is shown with.
      head: [
        { tag: 'meta', attrs: { property: 'og:image', content: 'https://max.hxkhan.dev/social.png' } },
        { tag: 'meta', attrs: { property: 'og:image:width', content: '1280' } },
        { tag: 'meta', attrs: { property: 'og:image:height', content: '640' } },
        { tag: 'meta', attrs: { name: 'twitter:card', content: 'summary_large_image' } },
        { tag: 'meta', attrs: { name: 'twitter:image', content: 'https://max.hxkhan.dev/social.png' } },
      ],
      social: [{ icon: 'github', label: 'GitHub', href: repoURL }],
      sidebar,
      customCss: [
        '@fontsource-variable/inter',
        '@fontsource/jetbrains-mono/400.css',
        '@fontsource/jetbrains-mono/500.css',
        './src/styles/theme.css',
      ],
      components: {
        SiteTitle: './src/components/SiteTitle.astro',
        ThemeSelect: './src/components/ThemeSelect.astro',
        Sidebar: './src/components/Sidebar.astro',
      },
      routeMiddleware: './src/routeData.ts',
      lastUpdated: false,
      pagination: true,
    }),
  ],
});
