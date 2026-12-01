import React, { useEffect } from 'react';
import { useSearchParams } from 'react-router-dom';
import { css } from '@emotion/css';
import { Pagination } from '@grafana/ui';

/** Rows per page of the lists that grow (Models, Alerts history, Teams). */
export const PAGE_SIZE = 50;

/** The URL parameter that holds the page (1-based; page 1 has none). */
export const PAGE_PARAM = 'page';

/** The pages `total` rows make: at least one. */
export function pageCount(total: number, size = PAGE_SIZE): number {
  return Math.max(1, Math.ceil(total / size));
}

/** `raw` (a `?page=` value) as a page that exists: a missing, non-numeric or out-of-range value gives the nearest page. */
export function clampPage(raw: string | null | undefined, total: number, size = PAGE_SIZE): number {
  const n = Math.floor(Number(raw));
  return Math.min(Math.max(Number.isFinite(n) ? n : 1, 1), pageCount(total, size));
}

/** The rows of `page` (1-based). */
export function pageRows<T>(rows: T[], page: number, size = PAGE_SIZE): T[] {
  return rows.slice((page - 1) * size, page * size);
}

/** `params` with the page removed: what a filter, a Clear or a tab change does, so the list starts at page 1. */
export function withoutPage(params: URLSearchParams): URLSearchParams {
  const next = new URLSearchParams(params);
  next.delete(PAGE_PARAM);
  return next;
}

/**
 * The page of a list as the URL's `?page=` (replace, not push, like the filters). `rows` are the rows the filters keep;
 * `ready` is false while the list is still read, so a shared link's page isn't cut back before the rows are there.
 * The page clamps when the list shrinks. `pager` is the Pagination to put under the list (the box's footer): null
 * while one page holds everything.
 */
export function usePaging<T>(rows: T[], ready = true) {
  const [params, setParams] = useSearchParams();
  const raw = params.get(PAGE_PARAM);
  const page = clampPage(raw, rows.length);
  const set = (p: number) =>
    setParams(
      (cur) => {
        const next = new URLSearchParams(cur);
        if (p > 1) {
          next.set(PAGE_PARAM, String(p));
        } else {
          next.delete(PAGE_PARAM);
        }
        return next;
      },
      { replace: true }
    );
  useEffect(() => {
    // The URL names a page that isn't there (a list that shrank, a stale link): the nearest page
    if (ready && raw !== null && (page === 1 ? true : String(page) !== raw)) {
      set(page);
    }
    // set only writes the URL
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [ready, raw, page]);
  const pages = pageCount(rows.length);
  return {
    page,
    rows: pageRows(rows, page),
    pager: pages > 1 ? <ListPager page={page} pages={pages} onPage={set} /> : null,
  };
}

/** Grafana's Pagination under a list, the same on every list that has one. */
export function ListPager({ page, pages, onPage }: { page: number; pages: number; onPage: (p: number) => void }) {
  return (
    <div data-testid="list-pager" className={wrap}>
      <Pagination currentPage={page} numberOfPages={pages} onNavigate={onPage} hideWhenSinglePage />
    </div>
  );
}

// Grafana's Pagination floats its buttons: the wrapper holds them and puts them at the right, under the list
const wrap = css({ display: 'flow-root', padding: '0 0 16px', textAlign: 'right', '& > div': { float: 'none' } });
