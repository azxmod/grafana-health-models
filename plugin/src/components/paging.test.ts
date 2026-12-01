import { clampPage, pageCount, pageRows, withoutPage } from './paging';

describe('paging', () => {
  it('counts pages, at least one', () => {
    expect(pageCount(0)).toBe(1);
    expect(pageCount(50)).toBe(1);
    expect(pageCount(51)).toBe(2);
    expect(pageCount(120)).toBe(3);
  });

  it('clamps a page from the URL to one that exists', () => {
    expect(clampPage(null, 120)).toBe(1);
    expect(clampPage('2', 120)).toBe(2);
    expect(clampPage('9', 120)).toBe(3);
    expect(clampPage('0', 120)).toBe(1);
    expect(clampPage('-4', 120)).toBe(1);
    expect(clampPage('abc', 120)).toBe(1);
    expect(clampPage('2', 10)).toBe(1);
  });

  it('slices a page', () => {
    const rows = Array.from({ length: 120 }, (_, i) => i);
    expect(pageRows(rows, 1)).toHaveLength(50);
    expect(pageRows(rows, 3)).toEqual(rows.slice(100));
  });

  it('drops the page and keeps the rest', () => {
    expect(withoutPage(new URLSearchParams('team=all&page=3')).toString()).toBe('team=all');
  });
});
