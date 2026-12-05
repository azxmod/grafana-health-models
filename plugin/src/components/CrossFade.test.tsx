import React from 'react';
import { act, render, screen } from '@testing-library/react';

import { CrossFade } from './CrossFade';

describe('CrossFade', () => {
  beforeEach(() => jest.useFakeTimers());
  afterEach(() => jest.useRealTimers());

  it('keeps the old content over the new place while it fades out, then drops it', () => {
    const { rerender } = render(<CrossFade id="a">first</CrossFade>);
    expect(screen.queryByTestId('crossfade-leaving')).toBeNull();
    rerender(<CrossFade id="b">second</CrossFade>);
    expect(screen.getByTestId('crossfade-leaving')).toHaveTextContent('first');
    expect(screen.getByText('second')).toBeInTheDocument();
    act(() => {
      jest.advanceTimersByTime(200);
    });
    expect(screen.queryByTestId('crossfade-leaving')).toBeNull();
    expect(screen.getByText('second')).toBeInTheDocument();
  });

  it('does not fade for a change of the content under the same id', () => {
    const { rerender } = render(<CrossFade id="a">loading</CrossFade>);
    rerender(<CrossFade id="a">loaded</CrossFade>);
    expect(screen.queryByTestId('crossfade-leaving')).toBeNull();
    expect(screen.getByText('loaded')).toBeInTheDocument();
  });

  it('replaces at once with reduced motion', () => {
    const match = jest.fn().mockReturnValue({ matches: true });
    const original = window.matchMedia;
    window.matchMedia = match as never;
    try {
      const { rerender } = render(<CrossFade id="a">first</CrossFade>);
      rerender(<CrossFade id="b">second</CrossFade>);
      expect(screen.queryByTestId('crossfade-leaving')).toBeNull();
    } finally {
      window.matchMedia = original;
    }
  });
});
