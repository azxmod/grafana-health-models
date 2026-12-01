import React from 'react';
import { render, screen } from '@testing-library/react';
import { dateTime, FieldType, toDataFrame } from '@grafana/data';

import { TimelineRows } from './TimelineRows';

const T = Date.parse('2026-01-01T10:00:00Z');
const HOUR = 3600000;
const range = { from: dateTime(T - 2 * HOUR), to: dateTime(T + 2 * HOUR), raw: { from: 'now-2h', to: 'now+2h' } };

const timeline = toDataFrame({
  refId: 'timeline',
  meta: { custom: { row: 'entity', title: 'Checkout', entity: 'checkout' } },
  fields: [
    { name: 'time', type: FieldType.time, values: [T - 2 * HOUR] },
    { name: 'state', type: FieldType.string, values: ['Healthy'] },
  ],
});

const notes = toDataFrame({
  refId: 'annotations',
  fields: [
    { name: 'time', type: FieldType.time, values: [T - HOUR, T] },
    { name: 'timeEnd', type: FieldType.time, values: [T + HOUR, null] },
    { name: 'text', type: FieldType.string, values: ['Maintenance: DB upgrade', 'A deploy'] },
    { name: 'tags', type: FieldType.string, values: ['azx-entity:checkout,kind=maintenance', 'azx-entity:checkout'] },
  ],
});

describe('TimelineRows annotations', () => {
  test('a region is a band over its time span, a note on a moment a diamond', () => {
    render(<TimelineRows frames={[timeline]} timeRange={range} timeZone="utc" annotations={[notes]} />);
    const band = screen.getByTestId('maintenance-band');
    expect(band).toHaveAttribute('aria-label', expect.stringContaining('Maintenance: DB upgrade'));
    // From a quarter to three quarters of the 4 h range
    expect(band.style.left).toBe('25%');
    expect(band.style.width).toBe('50%');
    expect(screen.getAllByRole('img', { name: /^Data annotation,/ })).toHaveLength(1);
  });

  test('a region is clipped to the range', () => {
    const wide = toDataFrame({
      refId: 'annotations',
      fields: [
        { name: 'time', type: FieldType.time, values: [T - 10 * HOUR] },
        { name: 'timeEnd', type: FieldType.time, values: [T + 10 * HOUR] },
        { name: 'text', type: FieldType.string, values: ['Maintenance'] },
        { name: 'tags', type: FieldType.string, values: ['azx-entity:checkout'] },
      ],
    });
    render(<TimelineRows frames={[timeline]} timeRange={range} timeZone="utc" annotations={[wide]} />);
    const band = screen.getByTestId('maintenance-band');
    expect(band.style.left).toBe('0%');
    expect(band.style.width).toBe('100%');
  });
});
