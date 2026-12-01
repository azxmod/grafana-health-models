import React from 'react';
import { render, screen } from '@testing-library/react';
import { dateTime, LoadingState, PanelProps } from '@grafana/data';

import { DAY, dailyFrame, T } from '../dailyFixture';
import { HealthGraphOptions } from '../types';
import { DailyStatusPanel } from './DailyStatusPanel';

function panel(width: number, options: Partial<HealthGraphOptions> = {}, notices: Array<{ text: string }> = []) {
  const frame = dailyFrame();
  frame.meta!.notices = notices as never;
  const props = {
    options: { view: 'timeline', display: 'dailyStatus', linkUrl: '/e/${__entity}', ...options } as HealthGraphOptions,
    data: {
      state: LoadingState.Done,
      series: [frame],
      timeRange: { from: dateTime(T), to: dateTime(T + 3 * DAY), raw: { from: 'now-3d', to: 'now' } },
    },
    width,
    height: 300,
    timeZone: 'utc',
    replaceVariables: (s: string) => s,
    fieldConfig: { defaults: {}, overrides: [] },
    id: 1,
  } as unknown as PanelProps<HealthGraphOptions>;
  return render(<DailyStatusPanel {...props} />);
}

describe('DailyStatusPanel', () => {
  test('a row per entity with a cell per day, the axis and a link to the entity', () => {
    panel(1200);
    expect(screen.getAllByTestId('daily-row')).toHaveLength(1);
    expect(screen.getAllByTestId('daily-cell')).toHaveLength(3);
    expect(screen.getByTestId('daily-axis')).toHaveTextContent('3 days agoToday');
    // The whole row is the link, cells included
    const row = screen.getByTestId('daily-row');
    expect(row.tagName).toBe('A');
    expect(row).toHaveAttribute('href', '/e/checkout');
    expect(row).toContainElement(screen.getAllByTestId('daily-cell')[0]);
  });

  test('every notice shows', () => {
    panel(1200, {}, [
      { text: 'Showing 50 entities; 3 more are left out.' },
      { text: 'History could not be read for: A, B' },
    ]);
    expect(screen.getByText(/Showing 50 entities/)).toBeInTheDocument();
    expect(screen.getByText(/could not be read for: A, B/)).toBeInTheDocument();
  });

  test('Chosen entities without a list asks for them', () => {
    panel(1200, { rows: 'entities', entities: ' , ' });
    expect(screen.getByText('Choose the entities')).toBeInTheDocument();
    expect(screen.queryByTestId('daily-row')).toBeNull();
  });

  test('the cells fill the row, no wider than their share', () => {
    panel(1200);
    const cell = screen.getAllByTestId('daily-cell')[0];
    expect(getComputedStyle(cell).maxWidth).toBe('');
    expect(getComputedStyle(cell.parentElement!).justifyContent).toBe('');
  });

  test('a maintenance day has the wrench in a wide cell and the bar when narrow', () => {
    const { unmount } = panel(1200);
    expect(screen.getAllByTestId('icon-wrench')).toHaveLength(1);
    unmount();
    panel(150);
    expect(screen.queryByTestId('icon-wrench')).toBeNull();
  });
});
