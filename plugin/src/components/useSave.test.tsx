import { act, renderHook } from '@testing-library/react';

import { useSave, withConflict } from './useSave';

const conflict = (current: { rev: number }) => ({
  status: 409,
  data: { message: 'Changed by admin', conflict: { rev: current.rev, current } },
});

describe('useSave', () => {
  it('is busy while the save runs and returns its value', async () => {
    const { result } = renderHook(() => useSave());
    let release!: (v: string) => void;
    let done!: Promise<unknown>;
    act(() => {
      done = result.current.run(() => new Promise<string>((r) => (release = r)));
    });
    expect(result.current.busy).toBe(true);
    await act(async () => {
      release('saved');
      await done;
    });
    expect(result.current.busy).toBe(false);
    await expect(done).resolves.toEqual({ ok: true, value: 'saved' });
  });

  it('keeps the message of a failure and clears it at the next save', async () => {
    const { result } = renderHook(() => useSave());
    await act(async () => {
      await result.current.run(() => Promise.reject({ data: { message: 'No database' } }));
    });
    expect(result.current.error).toBe('No database');
    await act(async () => {
      await result.current.run(() => Promise.resolve());
    });
    expect(result.current.error).toBeUndefined();
  });

  it('hands a 409 its current document, and says who changed it', async () => {
    const onConflict = jest.fn();
    const { result } = renderHook(() => useSave<{ rev: number }>(onConflict));
    let outcome: unknown;
    await act(async () => {
      outcome = await result.current.run(() => Promise.reject(conflict({ rev: 4 })));
    });
    expect(onConflict).toHaveBeenCalledWith({ rev: 4 }, { rev: 4, current: { rev: 4 } });
    expect(outcome).toMatchObject({ ok: false, error: 'Changed by admin', conflict: { rev: 4 } });
    expect(result.current.error).toBe('Changed by admin');
  });

  it('does not call onConflict for another failure', async () => {
    const onConflict = jest.fn();
    const { result } = renderHook(() => useSave(onConflict));
    await act(async () => {
      await result.current.run(() => Promise.reject({ status: 500, data: { message: 'boom' } }));
    });
    expect(onConflict).not.toHaveBeenCalled();
  });
});

describe('withConflict', () => {
  it('shows the current document of a 409 and still throws', async () => {
    const seen = jest.fn();
    const e = conflict({ rev: 2 });
    await expect(withConflict(() => Promise.reject(e), seen)).rejects.toBe(e);
    expect(seen).toHaveBeenCalledWith({ rev: 2 });
  });

  it('returns what the save returned', async () => {
    await expect(withConflict(() => Promise.resolve(7), jest.fn())).resolves.toBe(7);
  });
});
