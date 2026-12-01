import React from 'react';
import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import { dateTime, FieldType, toDataFrame } from '@grafana/data';

import { blockRows } from './nestedRows';
import { toRows } from './historyRows';
import { TimelineRows } from './TimelineRows';

const T = Date.parse('2026-01-01T10:00:00Z');
const HOUR = 3600000;
const range = { from: dateTime(T - 2 * HOUR), to: dateTime(T + 2 * HOUR), raw: { from: 'now-2h', to: 'now+2h' } };

const frame = (title: string, custom: Record<string, unknown>, entity?: string) =>
  toDataFrame({
    meta: { custom: { title, ...custom } },
    fields: [
      { name: 'time', type: FieldType.time, values: [T - 2 * HOUR] },
      { name: 'state', type: FieldType.string, values: ['Healthy'], labels: entity ? { entity } : undefined },
    ],
  });

// The model timeline: a root with one entity that nests another model's entity
const model = [
  frame('Portal', { row: 'entity', depth: 0, entity: 'portal' }),
  frame('Identity', {
    row: 'entity',
    depth: 1,
    entity: 'identity',
    nestedModel: 'custom/storefront',
    nestedEntity: 'storefront-app',
  }),
];

// What the nested entity's entityTimeline answers: itself, a signals group, a signal and a child
const nested = [
  frame('App service', { row: 'entity' }),
  frame('Signals', { row: 'signals' }),
  frame('Error rate', { row: 'signal' }),
  frame('Dependencies', { row: 'dependencies' }),
  frame('Database', { row: 'child' }, 'db'),
];

describe('nested rows', () => {
  test('only a row that nests another model can be opened', () => {
    const rows = toRows(model, T - 2 * HOUR, T + 2 * HOUR);
    expect(rows.map((r) => r.nest)).toEqual([undefined, { modelId: 'custom/storefront', entity: 'storefront-app' }]);
  });

  test('a block drops the nested entity itself and lists its groups one level under the row', () => {
    const [, row] = toRows(model, T - 2 * HOUR, T + 2 * HOUR);
    const block = blockRows(nested, T - 2 * HOUR, T + 2 * HOUR, row, 'custom/storefront');
    expect(block.map((r) => [r.label, r.depth, r.parent === row.key ? 'row' : 'group'])).toEqual([
      ['Signals', 2, 'row'],
      ['Error rate', 3, 'group'],
      ['Dependencies', 2, 'row'],
      ['Database', 3, 'group'],
    ]);
    // A child opens in the block's model
    expect(block[3].nest).toEqual({ modelId: 'custom/storefront', entity: 'db' });
  });

  test('a click reads the nested entity once and shows its rows', async () => {
    const load = jest.fn().mockResolvedValue(nested);
    render(<TimelineRows frames={model} timeRange={range} timeZone="utc" loadNested={load} />);
    expect(screen.queryByText('Error rate')).toBeNull();
    fireEvent.click(screen.getByLabelText('Expand Identity'));
    await waitFor(() => expect(screen.getByText('Error rate')).toBeInTheDocument());
    expect(load).toHaveBeenCalledWith('custom/storefront', 'storefront-app');
    // Closing and opening again reads nothing more
    fireEvent.click(screen.getByLabelText('Collapse Identity'));
    expect(screen.queryByText('Error rate')).toBeNull();
    fireEvent.click(screen.getByLabelText('Expand Identity'));
    expect(screen.getByText('Error rate')).toBeInTheDocument();
    expect(load).toHaveBeenCalledTimes(1);
  });

  test('a failed read says so under the row', async () => {
    const load = jest.fn().mockRejectedValue(new Error('no such entity'));
    render(<TimelineRows frames={model} timeRange={range} timeZone="utc" loadNested={load} />);
    fireEvent.click(screen.getByLabelText('Expand Identity'));
    await waitFor(() => expect(screen.getByText(/no such entity/)).toBeInTheDocument());
  });

  test('a row that nests an entity already open above it has no arrow', async () => {
    const ring = [
      frame('Identity', { row: 'entity', depth: 0, entity: 'identity', nestedModel: 'm', nestedEntity: 'e' }),
    ];
    const inner = [
      frame('Top', { row: 'entity' }),
      frame('Dependencies', { row: 'dependencies' }),
      frame('Again', { row: 'child', nestedModel: 'm', nestedEntity: 'e' }, 'again'),
      frame('Other', { row: 'child', nestedModel: 'm', nestedEntity: 'other' }, 'other'),
    ];
    const load = jest.fn().mockResolvedValue(inner);
    render(<TimelineRows frames={ring} timeRange={range} timeZone="utc" loadNested={load} />);
    fireEvent.click(screen.getByLabelText('Expand Identity'));
    await waitFor(() => expect(screen.getByText('Again')).toBeInTheDocument());
    expect(screen.queryByLabelText('Expand Again')).toBeNull();
    expect(screen.getByLabelText('Expand Other')).toBeInTheDocument();
  });

  test('a chain that comes back to the rows own model and entity has no arrow', () => {
    const own = [
      frame('Portal', { row: 'entity', depth: 0, entity: 'portal' }),
      frame('Back', { row: 'entity', depth: 1, entity: 'back', nestedModel: 'm', nestedEntity: 'portal' }),
      frame('Away', { row: 'entity', depth: 1, entity: 'away', nestedModel: 'm', nestedEntity: 'other' }),
    ];
    const load = jest.fn().mockResolvedValue(nested);
    render(<TimelineRows frames={own} timeRange={range} timeZone="utc" loadNested={load} own={{ modelId: 'm' }} />);
    expect(screen.queryByLabelText('Expand Back')).toBeNull();
    expect(screen.getByLabelText('Expand Away')).toBeInTheDocument();
  });

  test('a reference without a root entity name has no arrow', () => {
    const rows = toRows([frame('X', { row: 'entity', depth: 0, nestedModel: 'm', nestedModelName: 'chat' })], 0, 1);
    expect(rows[0].nest).toBeUndefined();
  });

  test('a Refresh keeps the opened rows and reads them again; another scope closes them', async () => {
    const load = jest.fn().mockResolvedValue(nested);
    const props = { timeRange: range, timeZone: 'utc', loadNested: load };
    const { rerender } = render(<TimelineRows frames={model} scope="a" {...props} />);
    fireEvent.click(screen.getByLabelText('Expand Identity'));
    await waitFor(() => expect(screen.getByText('Error rate')).toBeInTheDocument());
    // New frames of the same scope: still open, read once more
    rerender(<TimelineRows frames={[...model]} scope="a" {...props} />);
    await waitFor(() => expect(load).toHaveBeenCalledTimes(2));
    expect(screen.getByText('Error rate')).toBeInTheDocument();
    // Another entity or range: closed
    rerender(<TimelineRows frames={[...model]} scope="b" {...props} />);
    expect(screen.queryByText('Error rate')).toBeNull();
    expect(screen.getByLabelText('Expand Identity')).toBeInTheDocument();
  });
});
