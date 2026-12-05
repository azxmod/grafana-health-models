import { appResource, deleteResource, dsResource, getResource, postForm, postResource, putResource } from './resource';

const mockGet = jest.fn();
const mockPost = jest.fn();
const mockPut = jest.fn();
const mockDelete = jest.fn();
jest.mock('@grafana/runtime', () => ({
  getBackendSrv: () => ({ get: mockGet, post: mockPost, put: mockPut, delete: mockDelete }),
}));

const QUIET = { showErrorAlert: false, showSuccessAlert: false };
const notHolder = { status: 503, data: { code: 'not-holder' }, headers: { get: () => '0' } };

beforeEach(() => {
  [mockGet, mockPost, mockPut, mockDelete].forEach((m) => m.mockReset().mockResolvedValue({ ok: true }));
});

describe('the resource addresses', () => {
  it('name the app by its plugin ID and a datasource by its UID', () => {
    expect(appResource('model')).toBe('/api/plugins/azxmod-healthmodels-app/resources/model');
    expect(dsResource('ds1', 'acknowledge')).toBe('/api/datasources/uid/ds1/resources/acknowledge');
  });
});

describe('quiet calls', () => {
  it('read without the error toast', async () => {
    await getResource('/x', { id: 'a' });
    expect(mockGet).toHaveBeenCalledWith('/x', { id: 'a' }, undefined, { showErrorAlert: false });
  });

  it('save without the error and success toasts', async () => {
    await postResource('/x', { a: 1 });
    await putResource('/x', { a: 2 });
    await deleteResource('/x');
    expect(mockPost).toHaveBeenCalledWith('/x', { a: 1 }, QUIET);
    expect(mockPut).toHaveBeenCalledWith('/x', { a: 2 }, QUIET);
    expect(mockDelete).toHaveBeenCalledWith('/x', undefined, QUIET);
  });

  it('give a read its toasts back on request, and keep its headers', async () => {
    await getResource('/x', undefined, { quiet: false, headers: { Accept: 'application/json' } });
    expect(mockGet).toHaveBeenCalledWith('/x', undefined, undefined, { headers: { Accept: 'application/json' } });
  });

  it('post a form as urlencoded text', async () => {
    await postForm('/x', { card: 'a b', action: 'mute' });
    expect(mockPost).toHaveBeenCalledWith('/x', 'card=a+b&action=mute', {
      ...QUIET,
      headers: { 'Content-Type': 'application/x-www-form-urlencoded' },
    });
  });
});

describe('saves and the replica that does not hold the state', () => {
  it('send a save again while the replica refuses it', async () => {
    mockPut.mockRejectedValueOnce(notHolder).mockResolvedValue({ saved: true });
    await expect(putResource('/x', {})).resolves.toEqual({ saved: true });
    expect(mockPut).toHaveBeenCalledTimes(2);
  });

  it('do not repeat a read', async () => {
    mockGet.mockRejectedValue(notHolder);
    await expect(getResource('/x')).rejects.toBe(notHolder);
    expect(mockGet).toHaveBeenCalledTimes(1);
  });

  it('hand any other failure over at once', async () => {
    const conflict = { status: 409, data: { conflict: { rev: 3 } } };
    mockPost.mockRejectedValue(conflict);
    await expect(postResource('/x')).rejects.toBe(conflict);
    expect(mockPost).toHaveBeenCalledTimes(1);
  });
});
