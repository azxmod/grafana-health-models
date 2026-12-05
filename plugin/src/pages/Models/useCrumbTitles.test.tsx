import { act, renderHook } from '@testing-library/react';

import { useCrumbTitles } from './useCrumbTitles';

const nav = (hrefs: string[]) => {
  const el = document.createElement('nav');
  el.setAttribute('aria-label', 'Breadcrumbs');
  hrefs.forEach((h) => {
    const a = document.createElement('a');
    a.href = h;
    a.setAttribute('href', h);
    el.appendChild(a);
  });
  return el;
};
const flush = () => act(async () => {});

describe('useCrumbTitles', () => {
  let host: HTMLDivElement;
  beforeEach(() => {
    host = document.createElement('div');
    document.body.appendChild(host);
  });
  afterEach(() => host.remove());

  it('titles the crumbs that are there, and those Grafana adds later', async () => {
    const bar = nav(['/a']);
    host.appendChild(bar);
    renderHook(() =>
      useCrumbTitles([
        ['/a', 'via A'],
        ['/b', 'via B'],
      ])
    );
    expect(bar.querySelector('a')!.title).toBe('via A');
    const b = document.createElement('a');
    b.setAttribute('href', '/b');
    bar.appendChild(b);
    await flush();
    expect(b.title).toBe('via B');
  });

  it('follows breadcrumbs Grafana replaces, and ignores the rest of the page', async () => {
    host.appendChild(nav(['/a']));
    renderHook(() => useCrumbTitles([['/a', 'via A']]));
    const replaced = nav(['/a']);
    host.replaceChildren(replaced);
    await flush();
    expect(replaced.querySelector('a')!.title).toBe('via A');
    // a link outside the breadcrumbs is left alone
    const other = document.createElement('a');
    other.setAttribute('href', '/a');
    host.appendChild(other);
    await flush();
    expect(other.title).toBe('');
  });

  it('stops with the page', async () => {
    const bar = nav(['/a']);
    host.appendChild(bar);
    const { unmount } = renderHook(() => useCrumbTitles([['/a', 'via A']]));
    unmount();
    const late = document.createElement('a');
    late.setAttribute('href', '/a');
    bar.appendChild(late);
    await flush();
    expect(late.title).toBe('');
  });
});
