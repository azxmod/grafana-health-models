import { durationOptions, mutedText, muteTitle, readMute, setMute } from './muteResource';

describe('muteTitle and mutedText', () => {
  const at = '2026-10-24T09:00:00Z';
  it('asks before muting and says who muted it', () => {
    expect(muteTitle({ card: 'abc', commitment: 'Checkout', recovered: false })).toBe('Mute Checkout?');
    expect(mutedText({ card: 'abc', recovered: false })).toBeUndefined();
    const muted = { card: 'abc', commitment: 'Checkout', recovered: false, mute: { by: 'editor', at } };
    expect(muteTitle(muted)).toBe('Checkout is muted');
    expect(mutedText(muted)).toBe('until it recovers, by editor');
  });

  it('leaves out an unknown user (anonymous access)', () => {
    const muted = { card: 'abc', recovered: false, mute: { by: '', at, until: '2026-10-24T13:00:00Z' } };
    expect(muteTitle(muted)).toBe('This commitment is muted');
    expect(mutedText(muted)).toMatch(/^until \S/);
    expect(mutedText(muted)).not.toContain('by');
  });
});

const mockGet = jest.fn();
const mockPost = jest.fn();
jest.mock('@grafana/runtime', () => ({
  ...jest.requireActual('@grafana/runtime'),
  getBackendSrv: () => ({ get: mockGet, post: mockPost }),
}));

describe('durationOptions', () => {
  it('offers "until it recovers" only while the card hasn\'t recovered', () => {
    expect(durationOptions(false).map((d) => d.value)).toEqual(['1h', '4h', '24h', 'recovered']);
    expect(durationOptions(true).map((d) => d.value)).toEqual(['1h', '4h', '24h']);
  });
});

describe('the mute resource', () => {
  beforeEach(() => {
    mockGet.mockReset().mockResolvedValue({ card: 'abc', recovered: false });
    mockPost.mockReset().mockResolvedValue({ card: 'abc', recovered: false });
  });

  it("reads the card as JSON, without Grafana's error popup", async () => {
    await readMute('abc');
    expect(mockGet).toHaveBeenCalledWith(
      '/api/plugins/azxmod-healthmodels-app/resources/mute',
      { card: 'abc' },
      undefined,
      {
        showErrorAlert: false,
      }
    );
  });

  it('mutes with the duration and the trimmed reason, and unmutes', async () => {
    await setMute('abc', '4h', ' deploying ');
    expect(mockPost).toHaveBeenLastCalledWith(
      '/api/plugins/azxmod-healthmodels-app/resources/mute',
      'card=abc&action=mute&for=4h&reason=deploying&seen=none',
      expect.objectContaining({ headers: { 'Content-Type': 'application/x-www-form-urlencoded' } })
    );
    await setMute('abc', undefined, undefined, '2026-11-02T10:00:00Z');
    expect(mockPost).toHaveBeenLastCalledWith(
      '/api/plugins/azxmod-healthmodels-app/resources/mute',
      'card=abc&action=unmute&seen=2026-11-02T10%3A00%3A00Z',
      expect.anything()
    );
  });
});
