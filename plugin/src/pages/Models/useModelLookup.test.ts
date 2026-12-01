import { renderHook, act } from '@testing-library/react';

import { ModelStatus } from '../../components/AppConfig/status';
import { lookupState, LOOKUPS, LOOKUP_DELAY_MS, useModelLookup } from './useModelLookup';
import { mergeReads } from './reads';

const base = { found: false, loaded: true, loading: false, pending: false, tries: 0 };
const m = (id: string): ModelStatus => ({ id, name: id }) as ModelStatus;

describe('lookupState', () => {
  it('reads while the lists are not complete, never "missing"', () => {
    expect(lookupState({ ...base, loaded: false })).toBe('reading');
  });
  it('retries while a source failed and the model is not there, then shows the errors', () => {
    expect(lookupState({ ...base, pending: true })).toBe('retrying');
    expect(lookupState({ ...base, pending: true, tries: LOOKUPS })).toBe('failed');
  });
  it('says missing only when every source answered', () => {
    expect(lookupState(base)).toBe('missing');
    expect(lookupState({ ...base, found: true })).toBe('found');
  });
});

describe('mergeReads failures', () => {
  it('keeps the failed read as a failure beside the answered ones', () => {
    const r = mergeReads([
      { dsUid: 'a', dsName: 'A', source: 'Azure', error: 'timeout' },
      { dsUid: 'a', dsName: 'A', source: 'Custom', models: [] },
    ]);
    expect(r.failures).toEqual(['Azure: timeout']);
    expect(r.error).toBeUndefined();
  });

  it('says why when every read failed, as failures too: the models are not known, not none', () => {
    const r = mergeReads([
      { dsUid: 'a', dsName: 'A', source: 'Azure', error: 'timeout' },
      { dsUid: 'a', dsName: 'A', source: 'Custom', error: 'broken' },
    ]);
    expect(r.models).toEqual([]);
    expect(r.failures).toEqual(['Azure: timeout', 'Custom: broken']);
    expect(r.error).toBe('Azure: timeout\nCustom: broken');
  });

  it('keeps the models a failed refresh read before, with the failure', () => {
    const r = mergeReads([
      { dsUid: 'a', dsName: 'A', source: 'Azure', models: [m('/x/hm-a')], error: 'timeout' },
      { dsUid: 'a', dsName: 'A', source: 'Custom', models: [m('custom/shop')] },
    ]);
    expect(r.models.map((x) => x.status.id)).toEqual(['/x/hm-a', 'custom/shop']);
    expect(r.failures).toEqual(['Azure: timeout']);
    expect(r.error).toBeUndefined();
  });
});

describe('useModelLookup', () => {
  beforeEach(() => jest.useFakeTimers());
  afterEach(() => jest.useRealTimers());

  const args = (over: Partial<Parameters<typeof useModelLookup>[0]> = {}) => ({
    row: false,
    loaded: true,
    loading: false,
    pending: true,
    reloadNow: jest.fn(),
    id: 'x',
    ...over,
  });

  it('asks again after a growing wait while a source failed, then gives up with the errors', () => {
    const a = args();
    const { result, rerender } = renderHook((p) => useModelLookup(p), { initialProps: a });
    expect(result.current.state).toBe('retrying');
    act(() => jest.advanceTimersByTime(LOOKUP_DELAY_MS - 1));
    expect(a.reloadNow).not.toHaveBeenCalled();
    act(() => jest.advanceTimersByTime(1));
    expect(a.reloadNow).toHaveBeenCalledTimes(1);
    for (let n = 2; n <= LOOKUPS; n++) {
      rerender(a);
      act(() => jest.advanceTimersByTime(LOOKUP_DELAY_MS * n));
    }
    expect(a.reloadNow).toHaveBeenCalledTimes(LOOKUPS);
    expect(result.current.state).toBe('failed');
  });

  it('stops asking when the model turns up, and when the page goes', () => {
    const a = args();
    const { rerender, unmount } = renderHook((p) => useModelLookup(p), { initialProps: a });
    rerender({ ...a, row: true });
    act(() => jest.advanceTimersByTime(LOOKUP_DELAY_MS * 10));
    expect(a.reloadNow).not.toHaveBeenCalled();
    const b = args();
    const second = renderHook((p) => useModelLookup(p), { initialProps: b });
    second.unmount();
    unmount();
    act(() => jest.advanceTimersByTime(LOOKUP_DELAY_MS * 10));
    expect(b.reloadNow).not.toHaveBeenCalled();
  });
});
