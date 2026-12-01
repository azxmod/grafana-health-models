import React from 'react';
import { act, render, screen, waitFor } from '@testing-library/react';

import { useLeaveGuard } from './useLeaveGuard';

// The part of a router history the guard uses: a location, push and block
type Next = { pathname: string; search: string; hash: string };
let blocker: ((next: Next) => false | void) | undefined;
const history = {
  location: { pathname: '/models/x', search: '', hash: '' } as Next,
  block(fn: (next: Next) => false | void) {
    blocker = fn;
    return () => {
      blocker = undefined;
    };
  },
  push(to: string) {
    const [pathname, search = ''] = to.split('?');
    const next = { pathname, search: search ? `?${search}` : '', hash: '' };
    if (blocker?.(next) !== false) {
      history.location = next;
    }
  },
};
jest.mock('@grafana/runtime', () => ({
  locationService: {
    getHistory: () => history,
    push: (to: string) => history.push(to),
  },
}));

function Page({ dirty }: { dirty: boolean }) {
  return <div>{useLeaveGuard(dirty, 'model')}</div>;
}

describe('useLeaveGuard', () => {
  it('lets a clean page go', () => {
    const { unmount } = render(<Page dirty={false} />);
    act(() => history.push('/models'));
    expect(history.location.pathname).toBe('/models');
    unmount();
    act(() => history.push('/models/x'));
  });

  it('asks before a dirty page is left, and not for a change of the query', async () => {
    render(<Page dirty={true} />);
    act(() => history.push('/models/x?tab=alerts'));
    expect(history.location.search).toBe('?tab=alerts');
    act(() => history.push('/alerts'));
    expect(history.location.pathname).toBe('/models/x');
    expect(await screen.findByText('Unsaved changes')).toBeInTheDocument();
    act(() => screen.getByText('Discard').click());
    await waitFor(() => expect(history.location.pathname).toBe('/alerts'));
  });

  it('asks again for the next edits after a Discard on a page that stays mounted', async () => {
    history.push('/models/x');
    const { rerender } = render(<Page dirty={true} />);
    act(() => history.push('/alerts'));
    expect(await screen.findByText('Unsaved changes')).toBeInTheDocument();
    act(() => screen.getByText('Discard').click());
    await waitFor(() => expect(history.location.pathname).toBe('/alerts'));
    // The same page instance, another model, clean and then edited again
    rerender(<Page dirty={false} />);
    rerender(<Page dirty={true} />);
    act(() => history.push('/models'));
    expect(history.location.pathname).toBe('/alerts');
    expect(await screen.findByText('Unsaved changes')).toBeInTheDocument();
  });
});
