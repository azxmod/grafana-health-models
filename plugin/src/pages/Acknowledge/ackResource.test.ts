import { acknowledgeAlert, failedResult, notAcknowledgeable, readAlert } from './ackResource';

const mockGet = jest.fn();
const mockList = jest.fn();
const mockPost = jest.fn();
jest.mock('@grafana/runtime', () => ({
  ...jest.requireActual('@grafana/runtime'),
  getBackendSrv: () => ({ get: mockGet, post: mockPost }),
  getDataSourceSrv: () => ({ getList: mockList }),
}));

const ID = '/subscriptions/0/providers/Microsoft.AlertsManagement/alerts/a1';
const URL = '/api/datasources/uid/azxmod-healthmodels-datasource/resources/acknowledge';
const URL_B = '/api/datasources/uid/b/resources/acknowledge';

describe('the acknowledge resource', () => {
  beforeEach(() => {
    mockGet.mockReset().mockResolvedValue({});
    mockPost.mockReset().mockResolvedValue({});
    mockList.mockReturnValue([
      { uid: 'b', name: 'B' },
      { uid: 'azxmod-healthmodels-datasource', name: 'Main' },
    ]);
  });

  it('reads the alert through the first datasource that has it, in the route order, and acknowledges through it', async () => {
    mockGet.mockImplementation((url: string) =>
      Promise.resolve(url === URL_B ? { alert: { id: ID }, model: 'Shop' } : {})
    );
    const r = await readAlert(ID);
    expect(mockGet).toHaveBeenNthCalledWith(1, URL, { alert: ID }, undefined, { showErrorAlert: false });
    expect(r).toEqual({ alert: { id: ID }, model: 'Shop', dsUid: 'b' });
    await acknowledgeAlert(ID, 'b');
    expect(mockPost).toHaveBeenCalledWith(
      URL_B,
      'alert=%2Fsubscriptions%2F0%2Fproviders%2FMicrosoft.AlertsManagement%2Falerts%2Fa1',
      expect.objectContaining({ showErrorAlert: false })
    );
  });

  it('skips a datasource that fails, and answers with the first one when none has the alert', async () => {
    mockGet.mockImplementation((url: string) =>
      url === URL ? Promise.reject(new Error('down')) : Promise.resolve({ message: 'No such alert' })
    );
    expect(await readAlert(ID)).toEqual({ message: 'No such alert', dsUid: 'b' });
    mockGet.mockRejectedValue(new Error('down'));
    await expect(readAlert(ID)).rejects.toThrow('down');
  });
});

describe('notAcknowledgeable', () => {
  it('says why an alert is done with', () => {
    expect(notAcknowledgeable('New')).toBeUndefined();
    expect(notAcknowledgeable(undefined)).toBeUndefined();
    expect(notAcknowledgeable('acknowledged')).toBe('Already acknowledged');
    expect(notAcknowledgeable('Closed')).toBe('Closed in Azure');
  });
});

describe('failedResult', () => {
  it("keeps the resource's answer, which still names the alert", () => {
    const refusal = { alert: { id: ID, state: 'Closed' }, model: 'Online shop', message: 'Not acknowledged: closed' };
    expect(failedResult({ status: 400, data: refusal })).toEqual(refusal);
  });

  it("falls back to the HTTP error's message", () => {
    expect(failedResult({ status: 401, data: '', statusText: 'Unauthorized' })).toEqual({ message: 'Unauthorized' });
    expect(failedResult(new Error('offline'))).toEqual({ message: 'offline' });
  });
});
