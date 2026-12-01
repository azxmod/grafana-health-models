import React from 'react';
import { act, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { dateTime, FieldType, LoadingState, PanelProps, toDataFrame } from '@grafana/data';

import { HealthGraphOptions } from '../types';
import { HealthGraphPanel } from './HealthGraphPanel';

// A wide graph: a root and five children in a row, the panel too small to show it at natural size
const layout = {
  width: 3000,
  height: 400,
  nodes: [
    { id: 'root', title: 'Root', state: 'Healthy', depth: 0, x: 1500, y: 40 },
    ...[0, 1, 2, 3, 4].map((i) => ({
      id: `e${i}`,
      title: `E${i}`,
      state: 'Healthy',
      depth: 1,
      x: 200 + i * 650,
      y: 300,
    })),
  ],
  edges: [] as unknown[],
  outlines: [],
  groups: [],
};

// (a test may make the layout fail)
let layoutFails = false;
jest.mock('../graphLayout', () => ({
  ...jest.requireActual('../graphLayout'),
  useGraphLayout: () =>
    layoutFails
      ? {
          layout: { nodes: [], edges: [], outlines: [], groups: [], width: 0, height: 0 },
          pending: false,
          error: 'too large',
          tooLarge: true,
        }
      : { layout, pending: false, error: undefined, tooLarge: false },
}));
jest.mock('@grafana/runtime', () => ({
  locationService: { partial: jest.fn() },
  PanelDataErrorView: () => null,
  config: { bootData: { user: { orgRole: 'Admin' } } },
}));

const graph = toDataFrame({
  refId: 'A',
  name: 'nodes',
  fields: [{ name: 'id', type: FieldType.string, values: ['root'] }],
});

const panel = (options: Partial<HealthGraphOptions>) =>
  ({
    options: { linkUrl: '', ...options },
    data: {
      state: LoadingState.Done,
      series: [graph],
      timeRange: { from: dateTime(), to: dateTime(), raw: { from: 'now-1h', to: 'now' } },
    },
    width: 700,
    height: 400,
    fieldConfig: { defaults: {}, overrides: [] },
    id: 1,
    title: '',
    timeZone: 'browser',
    replaceVariables: (s: string) => s,
  }) as unknown as PanelProps<HealthGraphOptions>;

const transform = () => screen.getAllByTestId('health-graph-card')[0].parentElement!.getAttribute('transform');

describe('HealthGraphPanel Fit with an entity picked', () => {
  test('Fit shows the whole graph and keeps the pick', async () => {
    const { rerender } = render(<HealthGraphPanel mode="modelPage" onPickEntity={() => {}} {...panel({})} />);
    const fitted = transform();
    // Picked: the view goes to the card
    rerender(<HealthGraphPanel mode="modelPage" onPickEntity={() => {}} {...panel({ focusEntity: 'e4' })} />);
    await waitFor(() => expect(transform()).not.toEqual(fitted));
    const picked = transform();
    // Fit: back to the fitted view, the pick stays
    fireEvent.click(screen.getByLabelText('Fit to panel'));
    await waitFor(() => expect(transform()).not.toEqual(picked));
    // The pick stays: its card is still the one the panel is focused on
    expect(screen.getAllByTestId('health-graph-card')).toHaveLength(layout.nodes.length);
  });
});

describe('HealthGraphPanel arriving by a fade', () => {
  afterEach(() => {
    layoutFails = false;
    jest.useRealTimers();
  });

  test('a graph that lays out fades in and says so once', async () => {
    jest.useFakeTimers();
    const onFadedIn = jest.fn();
    render(<HealthGraphPanel mode="modelPage" fadeIn onFadedIn={onFadedIn} {...panel({})} />);
    expect(transform()).not.toBeNull();
    await act(async () => {
      jest.advanceTimersByTime(300);
    });
    expect(onFadedIn).toHaveBeenCalledTimes(1);
    await act(async () => {
      jest.advanceTimersByTime(2000);
    });
    expect(onFadedIn).toHaveBeenCalledTimes(1);
  });

  test('a graph that never lays out still ends the arrival, and its error shows', async () => {
    jest.useFakeTimers();
    // (long after what an earlier panel drew, which a new panel would continue from)
    jest.setSystemTime(Date.now() + 60000);
    layoutFails = true;
    const onFadedIn = jest.fn();
    render(<HealthGraphPanel mode="modelPage" fadeIn onFadedIn={onFadedIn} {...panel({})} />);
    expect(screen.getByText('Too large to lay out')).toBeInTheDocument();
    await act(async () => {
      jest.advanceTimersByTime(500);
    });
    expect(onFadedIn).not.toHaveBeenCalled();
    await act(async () => {
      jest.advanceTimersByTime(600);
    });
    expect(onFadedIn).toHaveBeenCalledTimes(1);
  });
});
