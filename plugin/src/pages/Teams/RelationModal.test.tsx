import React from 'react';
import { fireEvent, render, screen, within } from '@testing-library/react';

import { Subscription } from '../../models';
import { TreeRow } from '../../components/entityTree/tree';
import { RelationModal } from './RelationModal';

// Grafana's Combobox virtualizes its options, which jsdom can't lay out: a native select stands in for it
jest.mock('@grafana/ui', () => ({
  ...jest.requireActual('@grafana/ui'),
  Combobox: ({
    options,
    onChange,
    value,
    ...rest
  }: {
    options: Array<{ value: string; label: string }>;
    onChange: (o: { value: string }) => void;
    value: string | null;
  }) => (
    <select
      aria-label={rest['aria-label' as keyof typeof rest]}
      value={value ?? ''}
      onChange={(e) => onChange({ value: e.target.value })}
    >
      <option value="">Choose</option>
      {options.map((o) => (
        <option key={o.value} value={o.value}>
          {o.label}
        </option>
      ))}
    </select>
  ),
}));

const rows: TreeRow[] = [
  { id: 'shop', label: 'Shop', depth: 0, key: 'shop' },
  { id: 'checkout', label: 'Checkout', depth: 1, key: 'shop/checkout' },
  { id: 'queue', label: 'Order queue', depth: 2, key: 'shop/checkout/queue' },
  { id: 'search', label: 'Search', depth: 1, key: 'shop/search' },
];

type Saved = { key: string; name: string; subscription: Subscription };

const open = (saved: Saved | undefined, extra: { canAct?: boolean } = {}, onApply = jest.fn()) => {
  const onTarget = jest.fn();
  render(
    <RelationModal
      pickLabel="Team"
      modelName="online-shop"
      rows={rows}
      saved={saved}
      choices={[{ value: '2', label: 'Platform team' }]}
      target={saved ? '' : '2'}
      onTarget={onTarget}
      canAct={extra.canAct ?? true}
      actReason="Only the owner's admins"
      busy={false}
      onApply={onApply}
      onClose={jest.fn()}
    />
  );
  return onApply;
};

const platform = (subscription: Subscription): Saved => ({ key: '2', name: 'Platform team', subscription });

describe('RelationModal', () => {
  it('saves an Acts on pick with everything below it', () => {
    const onApply = open(platform({ kind: 'assigned', entities: ['search'] }));
    fireEvent.click(screen.getByRole('checkbox', { name: 'Checkout' }));
    fireEvent.click(screen.getByRole('button', { name: 'Save' }));
    const [key, value] = onApply.mock.calls[0];
    expect(key).toBe('2');
    expect(value.kind).toBe('assigned');
    expect([...value.entities].sort()).toEqual(['checkout', 'queue', 'search']);
  });

  it('shows what is selected and removes a line', () => {
    open(platform({ kind: 'assigned', entities: ['search', 'checkout'] }));
    expect(screen.getByTestId('selected-pane')).toHaveTextContent('Selected (2)');
    fireEvent.click(screen.getByRole('button', { name: 'Remove online-shop: Search' }));
    expect(screen.getByTestId('selected-pane')).toHaveTextContent('Selected (1)');
  });

  it('saves Follows of all entities as all, with its filter', () => {
    const onApply = open(platform({ kind: 'following', all: true, entities: [], filter: 'unhealthy' }));
    expect(within(screen.getByRole('group', { name: 'Entities' })).getByRole('radio', { name: 'All' })).toBeChecked();
    fireEvent.click(screen.getByRole('button', { name: 'Save' }));
    expect(onApply.mock.calls[0][1]).toMatchObject({ kind: 'following', all: true, entities: [], filter: 'unhealthy' });
  });

  it('saves Follows of some entities as those entities, not as all', () => {
    const onApply = open(platform({ kind: 'following', all: false, entities: ['search'], filter: 'all' }));
    fireEvent.click(screen.getByRole('button', { name: 'Save' }));
    expect(onApply.mock.calls[0][1]).toMatchObject({ kind: 'following', all: false, entities: ['search'] });
  });

  it('a new relation starts as All and is saved once the picker has a choice', () => {
    const onApply = open(undefined);
    fireEvent.click(screen.getByRole('button', { name: 'Save' }));
    expect(onApply.mock.calls[0][0]).toBe('2');
    expect(onApply.mock.calls[0][1]).toMatchObject({ kind: 'assigned' });
    expect([...onApply.mock.calls[0][1].entities].sort()).toEqual(['checkout', 'queue', 'search', 'shop']);
  });

  it('says why Acts on is not offered, and starts on Follows', () => {
    const onApply = open(undefined, { canAct: false });
    expect(screen.getByText("Only the owner's admins")).toBeInTheDocument();
    expect(screen.getByRole('radio', { name: 'Acts on' })).toBeDisabled();
    fireEvent.click(screen.getByRole('button', { name: 'Save' }));
    expect(onApply.mock.calls[0][1]).toMatchObject({ kind: 'following', all: true });
  });

  it('keeps the saved channel, and clears it when the team channel is chosen', () => {
    const onApply = open(platform({ kind: 'assigned', entities: ['search'], channel: '19:abc@thread.tacv2' }));
    fireEvent.click(screen.getByRole('button', { name: 'Save' }));
    expect(onApply.mock.calls[0][1]).toMatchObject({ channel: '19:abc@thread.tacv2' });
    fireEvent.click(screen.getByRole('radio', { name: "Team's channel" }));
    fireEvent.click(screen.getByRole('button', { name: 'Save' }));
    expect(onApply.mock.calls[1][1]).not.toHaveProperty('channel');
  });
});
