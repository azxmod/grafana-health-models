import { errorMessage, retryNotHolder } from './backend';

describe('errorMessage', () => {
  it("prefers the resource's message", () => {
    expect(errorMessage({ status: 403, data: { message: 'needs the Editor role' }, statusText: 'Forbidden' })).toBe(
      'needs the Editor role'
    );
    expect(errorMessage({ status: 502, data: '', statusText: 'Bad Gateway' })).toBe('Bad Gateway');
    expect(errorMessage(new Error('offline'))).toBe('offline');
  });
});

describe('retryNotHolder', () => {
  const notHolder = (retryAfter?: string) => ({
    status: 503,
    data: { code: 'not-holder', message: 'Another replica holds the state' },
    headers: { get: () => retryAfter ?? null },
  });

  it('sends the save again while a replica without the state refuses it, then returns the answer', async () => {
    const sleeps: number[] = [];
    const call = jest
      .fn()
      .mockRejectedValueOnce(notHolder('2'))
      .mockRejectedValueOnce(notHolder())
      .mockResolvedValue('saved');
    await expect(retryNotHolder(call, async (ms) => void sleeps.push(ms))).resolves.toBe('saved');
    expect(call).toHaveBeenCalledTimes(3);
    expect(sleeps).toEqual([2000, 1000]);
  });

  it('gives the last try’s error after four tries', async () => {
    const call = jest.fn().mockRejectedValue(notHolder());
    await expect(retryNotHolder(call, async () => {})).rejects.toMatchObject({ status: 503 });
    expect(call).toHaveBeenCalledTimes(4);
  });

  it('never sends again a failure without the code: No database, the wait for a handover, a conflict', async () => {
    for (const e of [
      { status: 503, data: { message: 'No database: not set' } },
      { status: 503, data: 'another instance of the plugin holds its state' },
      { status: 409, data: { conflict: {} } },
    ]) {
      const call = jest.fn().mockRejectedValue(e);
      await expect(retryNotHolder(call, async () => {})).rejects.toBe(e);
      expect(call).toHaveBeenCalledTimes(1);
    }
  });
});
