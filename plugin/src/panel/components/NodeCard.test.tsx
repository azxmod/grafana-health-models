import React from 'react';
import { render, screen } from '@testing-library/react';

import { PositionedNode } from '../graphLayout';
import { parseFrames } from '../data';
import { toDataFrame } from '@grafana/data';
import { NodeCard } from './NodeCard';

const node = (extra: Partial<PositionedNode> = {}): PositionedNode =>
  ({ id: 'checkout', title: 'Checkout', state: 'Unhealthy', depth: 1, x: 100, y: 50, ...extra }) as PositionedNode;

const card = (n: PositionedNode) =>
  render(
    <svg>
      <NodeCard node={n} ring={0} opacity={1} clickable={false} onClick={() => {}} />
    </svg>
  );

describe('NodeCard maintenance badge', () => {
  test('shows the real state with a Maintenance badge while the entity is in a window', () => {
    card(node({ maintenance: Date.parse('2026-10-25T14:00:00Z') }));
    expect(screen.getByTestId('maintenance-badge')).toHaveTextContent('Maintenance');
    expect(screen.getByTestId('maintenance-badge')).toHaveAttribute(
      'title',
      expect.stringMatching(/^In maintenance until/)
    );
    // The state is the real one, not grayed out
    expect(document.querySelector('circle')).toHaveAttribute('fill', '#F2495C');
  });

  test('has none outside a window', () => {
    card(node());
    expect(screen.queryByTestId('maintenance-badge')).not.toBeInTheDocument();
  });

  test('the badge comes from the nodes frame, 0 meaning none', () => {
    const frame = toDataFrame({
      name: 'nodes',
      fields: [
        { name: 'id', values: ['checkout', 'search'] },
        { name: 'maintenance', values: [1793000000000, 0] },
      ],
    });
    const { nodes } = parseFrames([frame]);
    expect(nodes.map((n) => n.maintenance)).toEqual([1793000000000, undefined]);
  });
});
