import { useEffect } from 'react';

const NAV = 'nav[aria-label="Breadcrumbs"]';
// How long to look for the breadcrumbs of a page that has none yet (Grafana draws them after the page)
const LOOK_MS = 200;
const LOOKS = 25;

/**
 * Titles (tooltips) for crumbs, by the crumb's address: Grafana draws the breadcrumb from the page's nav and has no
 * tooltip for a crumb, so the link gets its `title` as it appears. Only the breadcrumbs are watched (not the page): the
 * watch moves to the new element when Grafana replaces them, and ends with the page.
 */
export function useCrumbTitles(titles: Array<[href: string, title: string]>) {
  const key = JSON.stringify(titles);
  useEffect(() => {
    let nav: Element | null = null;
    let inside: MutationObserver | undefined;
    let around: MutationObserver | undefined;
    let timer: number | undefined;
    let looks = 0;
    const apply = () =>
      nav?.querySelectorAll<HTMLAnchorElement>('a').forEach((a) => {
        const title = titles.find(([href]) => href === a.getAttribute('href'))?.[1];
        if (title && a.title !== title) {
          a.title = title;
        }
      });
    const attach = () => {
      const found = document.querySelector(NAV);
      if (found === nav && nav) {
        return;
      }
      inside?.disconnect();
      around?.disconnect();
      nav = found;
      if (!nav) {
        if (looks++ < LOOKS) {
          timer = window.setTimeout(attach, LOOK_MS);
        }
        return;
      }
      apply();
      inside = new MutationObserver(apply);
      inside.observe(nav, { childList: true, subtree: true });
      // Replaced: its parent's children change
      around = new MutationObserver(attach);
      if (nav.parentElement) {
        around.observe(nav.parentElement, { childList: true });
      }
    };
    attach();
    return () => {
      window.clearTimeout(timer);
      inside?.disconnect();
      around?.disconnect();
    };
    // when the titles change
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [key]);
}
