import { act, renderHook } from '@testing-library/react';

import type { Row } from '../Models/row';
import { listReady, readAlerts } from './readAlerts';
import { useFiringAlerts } from './useFiringAlerts';

jest.mock('./readAlerts', () => ({ ...jest.requireActual('./readAlerts'), readAlerts: jest.fn() }));

const row = (dsUid: string, id: string): Row =>
  ({ dsUid, status: { id, name: id, activeAlerts: 1 } }) as unknown as Row;

const alert = (dsUid: string) => ({
  dsUid,
  modelId: 'm',
  modelName: 'm',
  entity: 'e',
  entityName: 'e',
  severity: 'Sev1',
  fired: 1,
  resolved: 0,
});

describe('the list is ready only when it can be said', () => {
  it('has rows, or every datasource answered', () => {
    expect(listReady(0, 1, 2)).toBe(false);
    expect(listReady(3, 1, 2)).toBe(true);
    expect(listReady(0, 2, 2)).toBe(true);
  });

  it('with two datasources, says nothing is firing only after both answered', async () => {
    const waiting: Array<() => void> = [];
    jest.mocked(readAlerts).mockImplementation(
      (ds: string) =>
        new Promise((resolve) => {
          waiting.push(() => resolve({ alerts: ds === 'ds2' ? [alert('ds2')] : [], notices: [] }));
        })
    );
    const rows = [row('ds1', 'a'), row('ds2', 'b')];
    const { result } = renderHook(() => useFiringAlerts(rows, 0, true));
    expect(result.current.ready).toBe(false);
    await act(async () => waiting[0]()); // ds1: no alerts, ds2 still being asked
    expect(result.current.ready).toBe(false);
    await act(async () => waiting[1]());
    expect(result.current.ready).toBe(true);
    expect(result.current.alerts).toHaveLength(1);
  });

  it('shows the rows of one datasource while the other is pending', async () => {
    const waiting: Array<() => void> = [];
    jest.mocked(readAlerts).mockImplementation(
      (ds: string) =>
        new Promise((resolve) => {
          waiting.push(() => resolve({ alerts: ds === 'ds1' ? [alert('ds1')] : [], notices: [] }));
        })
    );
    const rows = [row('ds1', 'a'), row('ds2', 'b')];
    const { result } = renderHook(() => useFiringAlerts(rows, 1, true));
    await act(async () => waiting[0]());
    expect(result.current.ready).toBe(true);
    expect(result.current.alerts).toHaveLength(1);
  });
});
