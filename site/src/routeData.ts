// Narrows the side panel to the section of the page being shown, and keeps the
// previous and next links inside that section. The sections themselves are the
// tabs in the header (src/components/SiteTitle.astro).
import { defineRouteMiddleware } from '@astrojs/starlight/route-data';

export const onRequest = defineRouteMiddleware((context) => {
  const route = context.locals.starlightRoute;
  type Entry = (typeof route.sidebar)[number];
  type Link = Extract<Entry, { type: 'link' }>;

  const holdsCurrent = (entry: Entry): boolean =>
    entry.type === 'link' ? entry.isCurrent : entry.entries.some(holdsCurrent);
  const section = route.sidebar.find((entry) => entry.type === 'group' && holdsCurrent(entry));
  if (!section || section.type !== 'group') return;

  const links: Link[] = [];
  const collect = (entries: Entry[]) => {
    for (const entry of entries) {
      if (entry.type === 'link') links.push(entry);
      else collect(entry.entries);
    }
  };
  collect(section.entries);
  const at = links.findIndex((link) => link.isCurrent);

  route.sidebar = section.entries;
  route.pagination = { prev: links[at - 1], next: links[at + 1] };
});
