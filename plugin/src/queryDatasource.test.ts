import { throwError } from 'rxjs';
import { getBackendSrv } from '@grafana/runtime';

import { queryDatasource } from './backend';

jest.mock('@grafana/runtime', () => ({ getBackendSrv: jest.fn(), toDataQueryResponse: jest.fn() }));

describe('queryDatasource', () => {
  it("throws the datasource's own message, not the HTTP status text", async () => {
    (getBackendSrv as jest.Mock).mockReturnValue({
      fetch: () =>
        throwError(() => ({
          status: 400,
          statusText: 'Bad Request',
          data: {
            results: {
              A: { status: 400, error: 'Azure Resource Manager returned HTTP 422 (UnsupportedResourceType): no' },
            },
          },
        })),
    });
    await expect(queryDatasource('ds', { queryType: 'x' }, { from: 'now-1h', to: 'now' })).rejects.toThrow(
      'Azure Resource Manager returned HTTP 422 (UnsupportedResourceType): no'
    );
  });

  it('passes any other failure on as it was', async () => {
    const e = { status: 502, statusText: 'Bad Gateway', data: '' };
    (getBackendSrv as jest.Mock).mockReturnValue({ fetch: () => throwError(() => e) });
    await expect(queryDatasource('ds', {}, { from: 'now-1h', to: 'now' })).rejects.toBe(e);
  });
});
