import { actResolve, readResolve, resolveHelp, resolveTitle } from './resolveResource';

const mockGet = jest.fn();
const mockPost = jest.fn();
jest.mock('@grafana/runtime', () => ({
  ...jest.requireActual('@grafana/runtime'),
  getBackendSrv: () => ({ get: mockGet, post: mockPost }),
}));

describe('resolveTitle and resolveHelp', () => {
  it('names the commitment and what was found', () => {
    expect(resolveTitle({ canResolve: true, outcome: 'resolve', commitment: 'Checkout' })).toBe(
      'Checkout: the alert has stopped'
    );
    expect(resolveTitle({ canResolve: true, outcome: 'keep', commitment: 'Checkout' })).toBe(
      'Checkout: the alert still fires'
    );
    expect(resolveTitle({ canResolve: true, outcome: 'keep', commitment: 'Checkout', done: true })).toBe(
      'Checkout is connected to Grafana again'
    );
    expect(resolveTitle({ canResolve: true, outcome: 'closed' })).toBe('This card: the card is closed');
  });

  it('says what Resolve and Reconnect do', () => {
    expect(resolveHelp({ canResolve: true, outcome: 'resolve' })).toMatch(/redrawn as closed/);
    expect(resolveHelp({ canResolve: true, outcome: 'reconnect' })).toMatch(/take the card back/);
    expect(resolveHelp({ canResolve: true })).toBe('');
  });
});

describe('the resolve resource', () => {
  beforeEach(() => jest.clearAllMocks());

  it('reads with the token', async () => {
    mockGet.mockResolvedValue({ canResolve: true, outcome: 'resolve' });
    await readResolve({ token: 'tok.en' });
    expect(mockGet.mock.calls[0][0]).toMatch(/resources\/resolve$/);
    expect(mockGet.mock.calls[0][1]).toEqual({ c: 'tok.en' });
  });

  it('reads and posts by a pasted link too', async () => {
    mockGet.mockResolvedValue({ canResolve: true, outcome: 'orphan' });
    await readResolve({ link: 'https://teams.microsoft.com/l/message/19%3Aa%40thread.tacv2/1' });
    expect(mockGet.mock.calls[0][1]).toEqual({ link: 'https://teams.microsoft.com/l/message/19%3Aa%40thread.tacv2/1' });
  });

  it('posts the action as a form, without an address of its own', async () => {
    mockPost.mockResolvedValue({ canResolve: true, done: true });
    await actResolve({ token: 'tok.en' }, 'reconnect');
    const form = new URLSearchParams(mockPost.mock.calls[0][1]);
    expect(form.get('c')).toBe('tok.en');
    expect(form.get('action')).toBe('reconnect');
    expect(form.has('base')).toBe(false);
  });
});
