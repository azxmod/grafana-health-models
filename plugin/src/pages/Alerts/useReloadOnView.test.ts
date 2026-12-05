import { renderHook } from '@testing-library/react';

import { useReloadOnView } from './useReloadOnView';

describe('useReloadOnView', () => {
  it('reads again when the view changes, not on the first render or a re-render', () => {
    const reload = jest.fn();
    const { rerender } = renderHook(({ view }) => useReloadOnView(view, reload), { initialProps: { view: 'firing' } });
    expect(reload).not.toHaveBeenCalled();
    rerender({ view: 'firing' });
    expect(reload).not.toHaveBeenCalled();
    rerender({ view: 'history' });
    expect(reload).toHaveBeenCalledTimes(1);
    rerender({ view: 'firing' });
    expect(reload).toHaveBeenCalledTimes(2);
  });
});
