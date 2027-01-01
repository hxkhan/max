// The site's pages, in the order the side panel shows them. `src` is a page's
// Markdown file, relative to the repository's root: most are the repository's own
// docs, and scripts/sync.mjs copies them into src/content/docs.
export const sections = [
  { id: 'guide', name: 'Guide', groups: [
    { name: 'Guide', pages: [
      { slug: 'getting-started', label: 'Getting started', src: 'site/content/getting-started.md' },
      { slug: 'host-functions', label: 'Host functions in Go', src: 'site/content/host-functions.md' },
      { slug: 'memory', label: 'Memory and values', src: 'site/content/memory.md' },
      { slug: 'traps', label: 'Traps and interrupts', src: 'site/content/traps.md' },
      { slug: 'instances', label: 'Instances and pools', src: 'site/content/instances.md' },
      { slug: 'wasi', label: 'Running WASI programs', src: 'docs/wasi.md' },
    ] },
    { name: 'Starting faster', pages: [
      { slug: 'cache', label: 'The module cache', src: 'docs/cache.md' },
      { slug: 'aot', label: 'Images compiled ahead of time', src: 'docs/aot.md' },
    ] },
    { name: 'Going further', pages: [
      { slug: 'quickjs', label: 'Example: JavaScript with QuickJS', src: 'site/content/quickjs.md' },
      { slug: 'configuration', label: 'Configuration and platforms', src: 'site/content/configuration.md' },
    ] },
  ] },
  { id: 'reference', name: 'Reference', groups: [
    { name: 'Reference', pages: [
      { slug: 'cli', label: 'The max command', src: 'docs/cli.md' },
      { slug: 'webassembly', label: 'WebAssembly features', src: 'docs/spec_compliance.md' },
    ] },
    { name: 'Project', pages: [
      { slug: 'changelog', label: 'Changelog', src: 'CHANGELOG.md' },
    ] },
  ] },
  { id: 'internals', name: 'Internals', groups: [
    { name: 'Overview', pages: [
      { slug: 'architecture', label: 'Architecture', src: 'docs/architecture.md' },
      { slug: 'testing', label: 'Testing', src: 'docs/testing.md' },
    ] },
    { name: 'Compiler', pages: [
      { slug: 'compiler', label: 'The compiler', src: 'docs/compiler.md' },
      { slug: 'ir', label: 'The IR', src: 'docs/ir.md' },
      { slug: 'register-allocation', label: 'Register allocation', src: 'docs/register_allocation.md' },
      { slug: 'optimizations', label: 'Optimizations', src: 'docs/optimizations.md' },
      { slug: 'arm64', label: 'The arm64 backend', src: 'docs/arm64.md' },
    ] },
    { name: 'Runtime', pages: [
      { slug: 'runtime', label: 'The runtime', src: 'docs/runtime.md' },
      { slug: 'virtual-stack', label: 'The virtual stack and stack traces', src: 'docs/virtual_stack.md' },
    ] },
    { name: 'Safety', pages: [
      { slug: 'memory-safety', label: 'Memory safety', src: 'docs/memory_safety.md' },
      { slug: 'guard-pages', label: 'Guard pages', src: 'docs/guard_pages.md' },
    ] },
  ] },
  { id: 'benchmarks', name: 'Benchmarks', groups: [
    { name: 'Benchmarks', pages: [
      { slug: 'results', label: 'Results', src: 'site/content/benchmarks.md' },
    ] },
  ] },
];

export const repoURL = 'https://github.com/hxkhan/max';

// A page's address below the site's base, without slashes at either end.
export const pagePath = (section, page) => `${section.id}/${page.slug}`;

// Every page, with its section and its address.
export const pages = sections.flatMap((section) =>
  section.groups.flatMap((group) =>
    group.pages.map((page) => ({ ...page, section, group, path: pagePath(section, page) }))));

// The sidebar in Starlight's form: one group for each section, which
// src/routeData.ts narrows to the section of the page being shown.
export const sidebar = sections.map((section) => ({
  label: section.name,
  items: section.groups.map((group) => ({
    label: group.name,
    items: group.pages.map((page) => ({ label: page.label, slug: pagePath(section, page) })),
  })),
}));
