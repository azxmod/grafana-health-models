import React from 'react';
import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import { dateTime, FieldType, toDataFrame } from '@grafana/data';

import { queryDatasource } from '../../../backend';
import { EntityTile } from './EntityTile';

jest.mock('../../../backend', () => ({ queryDatasource: jest.fn(), errorMessage: (e: unknown) => String(e) }));
jest.mock('@grafana/runtime', () => ({
  PanelRenderer: () => null,
  config: { appSubUrl: '' },
  locationService: {
    getSearchObject: () => ({}),
    getLocationObservable: () => ({ subscribe: () => ({ unsubscribe: () => {} }) }),
    partial: jest.fn(),
    push: jest.fn(),
  },
}));
jest.mock('../EntityHeader', () => ({
  EntityHeader: ({ data }: { data: { series: Array<{ name?: string }> } }) => (
    <div data-testid="header">{data.series[0]?.name}</div>
  ),
}));
jest.mock('../drawer/AnnotationNotes', () => ({ AnnotationNotes: () => <div>notes</div> }));
jest.mock('../TimelineRows', () => ({ TimelineRows: () => <div>rows</div> }));

(globalThis as any).ResizeObserver = class {
  observe() {}
  disconnect() {}
};

const answer = (name: string) =>
  Promise.resolve([toDataFrame({ name, fields: [{ name: 'x', type: FieldType.number, values: [1] }] })]);

const answering = (_ds: string, q: { queryType: string; entity: string }) =>
  q.queryType === 'modelFeatures' ? Promise.resolve([]) : answer(q.entity);

const TIME = { from: dateTime(0), to: dateTime(3600000), raw: { from: 'now-1h', to: 'now' } };

function props(entity: string) {
  return {
    dsUid: 'ds',
    modelId: 'm',
    entity,
    timeRange: TIME,
    timeZone: 'browser',
    onOpenModel: () => {},
    onSchedule: () => {},
  };
}

const featuresFrame = (names: string[]) =>
  Promise.resolve([toDataFrame({ fields: [{ name: 'value', type: FieldType.string, values: names }] })]);

describe('EntityTile', () => {
  it('shows Signals only for an entity that has signals, and Incidents always', async () => {
    (queryDatasource as jest.Mock).mockImplementation((_ds: string, q: { queryType: string; entity: string }) =>
      q.queryType === 'modelFeatures'
        ? featuresFrame([])
        : q.queryType === 'signals'
          ? Promise.resolve([
              toDataFrame({
                fields: [
                  { name: 'Name', type: FieldType.string, values: ['latency'] },
                  { name: 'Status', type: FieldType.string, values: ['Healthy'] },
                ],
              }),
            ])
          : answer(q.entity)
    );
    render(<EntityTile {...props('chat')} />);
    await waitFor(() => expect(screen.getByText('Signals')).toBeTruthy());
    expect(screen.getByText('Incidents')).toBeTruthy();
    fireEvent.click(screen.getByText('Signals'));
    await waitFor(() => expect(screen.getByText('latency')).toBeTruthy());
  });

  it('shows the header and the timeline when only Resource Health fails, and the error in its tab', async () => {
    (queryDatasource as jest.Mock).mockImplementation((_ds: string, q: { queryType: string; entity: string }) => {
      if (q.queryType === 'modelFeatures') {
        return featuresFrame(['resourceHealth']);
      }
      return q.queryType === 'resourceHealthEvents' ? Promise.reject('Azure answered 403') : answer(q.entity);
    });
    render(<EntityTile {...props('chat')} />);
    await waitFor(() => expect(screen.getAllByTestId('header')[0].textContent).toBe('chat'));
    expect(screen.getByText('rows')).toBeTruthy();
    expect(screen.queryByText("Can't read the entity")).toBeNull();
    fireEvent.click(screen.getByText('Resource Health'));
    await waitFor(() => expect(screen.getByText('Azure answered 403')).toBeTruthy());
    expect(screen.getByText("Can't read Resource Health")).toBeTruthy();
  });

  it('shows the error in the timeline tab when only the timeline fails', async () => {
    (queryDatasource as jest.Mock).mockImplementation((_ds: string, q: { queryType: string; entity: string }) =>
      q.queryType === 'entityTimeline'
        ? Promise.reject('no history')
        : q.queryType === 'modelFeatures'
          ? featuresFrame([])
          : answer(q.entity)
    );
    render(<EntityTile {...props('chat')} />);
    await waitFor(() => expect(screen.getByText('no history')).toBeTruthy());
    expect(screen.getAllByTestId('header')[0].textContent).toBe('chat');
  });

  it('has no Resource Health tab for an entity without that feature, and no query for it', async () => {
    const mock = queryDatasource as jest.Mock;
    mock.mockClear();
    mock.mockImplementation(answering);
    render(<EntityTile {...props('chat')} />);
    await waitFor(() => expect(screen.getAllByTestId('header')[0].textContent).toBe('chat'));
    expect(screen.queryByText('Resource Health')).toBeNull();
    expect(mock.mock.calls.some(([, q]) => q.queryType === 'resourceHealthEvents')).toBe(false);
  });

  it('keeps the previous content while the next entity loads', async () => {
    const mock = queryDatasource as jest.Mock;
    mock.mockClear();
    mock.mockImplementation(answering);
    const { rerender } = render(<EntityTile {...props('chat')} />);
    await waitFor(() => expect(screen.getAllByTestId('header')[0].textContent).toBe('chat'));

    mock.mockImplementation(() => new Promise(() => {}));
    rerender(<EntityTile {...props('checkout')} />);
    expect(screen.getAllByTestId('header')[0].textContent).toBe('chat');
    expect(screen.getByTestId('entity-tile').getAttribute('aria-busy')).toBe('true');

    mock.mockImplementation(answering);
    rerender(<EntityTile {...props('stock')} />);
    await waitFor(() => expect(screen.getAllByTestId('header')[0].textContent).toBe('stock'));
    expect(screen.getByTestId('entity-tile').getAttribute('aria-busy')).toBe('false');
  });
});
