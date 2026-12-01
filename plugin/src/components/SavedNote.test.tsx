import React from 'react';
import { act, render, screen } from '@testing-library/react';
import { useSavedNote } from './SavedNote';

function Probe({ changed }: { changed: boolean }) {
  const n = useSavedNote();
  return (
    <>
      <button onClick={() => n.show('Saved')}>go</button>
      {n.status(changed)}
    </>
  );
}

describe('useSavedNote', () => {
  beforeEach(() => jest.useFakeTimers());
  afterEach(() => jest.useRealTimers());

  it('shows the word, then removes it by itself', () => {
    render(<Probe changed={false} />);
    expect(screen.queryByTestId('saved-note')).toBeNull();
    act(() => screen.getByText('go').click());
    expect(screen.getByTestId('saved-note')).toHaveTextContent('Saved');
    act(() => jest.advanceTimersByTime(4100));
    expect(screen.queryByTestId('saved-note')).toBeNull();
  });

  it('shows Unsaved changes instead of the note while there are changes', () => {
    const { rerender } = render(<Probe changed={false} />);
    act(() => screen.getByText('go').click());
    rerender(<Probe changed />);
    expect(screen.getByTestId('unsaved-note')).toHaveTextContent('Unsaved changes');
    expect(screen.queryByTestId('saved-note')).toBeNull();
  });
});
