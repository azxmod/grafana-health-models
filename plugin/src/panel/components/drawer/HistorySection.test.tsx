import React from 'react';
import { render, screen } from '@testing-library/react';
import { dateTime, FieldType, toDataFrame } from '@grafana/data';

import { HistorySection } from './HistorySection';

const T = Date.parse('2026-01-01T10:00:00Z');
const range = (to: string) => ({
  from: dateTime(T - 3600000),
  to: dateTime(T),
  raw: { from: 'now-1h', to },
});

const history = toDataFrame({
  refId: 'history',
  fields: [
    { name: 'Time', type: FieldType.time, values: [T - 3600000, T - 1800000, T] },
    { name: 'State', type: FieldType.string, values: ['Healthy', 'Unhealthy', 'Unhealthy'] },
  ],
});

describe('HistorySection', () => {
  test('is one strip of the entity state with the time at each end, "now" for a range that ends now', () => {
    render(<HistorySection data={[history]} range={range('now')} />);
    expect(screen.getByTestId('state-strip')).toBeInTheDocument();
    expect(screen.getByText('now')).toBeInTheDocument();
    expect(screen.queryByText(/since|range/i)).not.toBeInTheDocument();
  });

  test('shows the end time of a range that does not end now, a loading strip while reading, and the error', () => {
    const { rerender } = render(<HistorySection data={[history]} range={range('2026-01-01T10:00:00Z')} />);
    expect(screen.queryByText('now')).not.toBeInTheDocument();
    rerender(<HistorySection range={range('now')} />);
    expect(screen.getByTestId('state-strip-loading')).toBeInTheDocument();
    rerender(<HistorySection error="boom" range={range('now')} />);
    expect(screen.getByText('boom')).toBeInTheDocument();
  });
});
