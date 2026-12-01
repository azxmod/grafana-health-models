import React from 'react';
import { MemoryRouter, useLocation } from 'react-router-dom';
import { act, renderHook } from '@testing-library/react';

import { useUrlParams } from './useUrlParams';

function setup(search: string, resetPage = false) {
  const wrapper = ({ children }: { children: React.ReactNode }) => (
    <MemoryRouter initialEntries={[`/p${search}`]}>{children}</MemoryRouter>
  );
  return renderHook(
    () => {
      const urls = useUrlParams(resetPage);
      return { ...urls, search: useLocation().search };
    },
    { wrapper }
  );
}

describe('useUrlParams', () => {
  test('set writes a parameter and an empty value removes it', () => {
    const { result } = setup('?a=1');
    act(() => result.current.set('b', '2'));
    expect(result.current.search).toBe('?a=1&b=2');
    act(() => result.current.set('a'));
    expect(result.current.search).toBe('?b=2');
  });

  test('alsoClear removes the other parameters in the same update', () => {
    const { result } = setup('?model=m&entity=e');
    act(() => result.current.set('model', 'n', { alsoClear: ['entity'] }));
    expect(result.current.search).toBe('?model=n');
  });

  test('clear removes several parameters', () => {
    const { result } = setup('?area=a&model=m&x=1');
    act(() => result.current.clear(['area', 'model']));
    expect(result.current.search).toBe('?x=1');
  });

  test('resetPage drops the page', () => {
    const { result } = setup('?page=3&q=a', true);
    act(() => result.current.set('q', 'b'));
    expect(result.current.search).toBe('?q=b');
  });

  test('without resetPage the page stays', () => {
    const { result } = setup('?page=3&q=a');
    act(() => result.current.set('q', 'b'));
    expect(result.current.search).toBe('?page=3&q=b');
  });
});
