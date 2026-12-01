import React from 'react';
import { fireEvent, render, screen, within } from '@testing-library/react';

import { TargetRows } from './TargetRows';
import { TargetForm } from './maintenanceResource';
import { EntityRow } from './entities';

const models = [
  { value: 'a/shop', label: 'shop' },
  { value: 'b/other', label: 'other' },
];

const info: EntityRow[] = [
  { name: 'shop', title: 'Shop', icon: '', parent: '', root: true },
  { name: 'web', title: 'Web', icon: '', parent: 'Shop', root: false },
  { name: 'queue', title: 'Queue', icon: '', parent: 'Shop', root: false },
];
const tree = [
  { id: 'shop', label: 'Shop', depth: 0, key: 'shop' },
  { id: 'web', label: 'Web', depth: 1, key: 'shop/web' },
  { id: 'queue', label: 'Queue', depth: 1, key: 'shop/queue' },
];

const renderRows = (targets: TargetForm[], onChange = jest.fn(), tried = false) => {
  render(
    <TargetRows
      targets={targets}
      onChange={onChange}
      models={models}
      nameOf={(id) => id.split('/')[1]}
      entities={{ 'a/shop': info }}
      trees={{ 'a/shop': tree }}
      tried={tried}
    />
  );
  return onChange;
};

const modelTarget = (modelId: string): TargetForm => ({ modelId, entities: [] });

describe('TargetRows', () => {
  it('has Select targets in the title row and a hint while there is no target', () => {
    renderRows([]);
    expect(screen.getByRole('button', { name: 'Select targets' })).toBeInTheDocument();
    expect(screen.getByText(/No target yet/)).toBeInTheDocument();
    expect(screen.queryByTestId('maintenance-target')).not.toBeInTheDocument();
  });

  it('asks for a target once Schedule was tried', () => {
    renderRows([], jest.fn(), true);
    expect(screen.getByText('Select at least one target: a model or entities of it.')).toBeInTheDocument();
  });

  it('shows a card per target: the name and a badge (Model, or Entities with the chosen ones on a second row), Remove', () => {
    renderRows([{ modelId: 'a/shop', entities: ['web', 'queue'] }, modelTarget('b/other')]);
    const [first, second] = screen.getAllByTestId('maintenance-target');
    expect(first).toHaveTextContent('shop');
    expect(within(first).getByText('Entities')).toBeInTheDocument();
    expect(first).toHaveTextContent('Web, Queue');
    expect(within(first).getByRole('button', { name: 'Remove shop' })).toBeInTheDocument();
    expect(within(second).getByText('Model')).toBeInTheDocument();
    expect(within(second).queryByText('Entities')).not.toBeInTheDocument();
    expect(second).not.toHaveTextContent('All entities');
    // a card has no editor of its own
    expect(screen.queryByRole('checkbox')).not.toBeInTheDocument();
  });

  it('removes a card at once, without asking', () => {
    const onChange = renderRows([modelTarget('a/shop'), modelTarget('b/other')]);
    fireEvent.click(screen.getByRole('button', { name: 'Remove shop' }));
    expect((onChange.mock.calls[0][0] as TargetForm[]).map((t) => t.modelId)).toEqual(['b/other']);
  });

  it('opens one modal with every model; ticking a model and Apply makes it a target of all its entities', () => {
    const onChange = renderRows([]);
    fireEvent.click(screen.getByRole('button', { name: 'Select targets' }));
    const dialog = screen.getByRole('dialog');
    expect(within(dialog).getByRole('checkbox', { name: 'shop' })).not.toBeChecked();
    expect(within(dialog).getByRole('checkbox', { name: 'other' })).not.toBeChecked();
    fireEvent.click(within(dialog).getByRole('checkbox', { name: 'other' }));
    fireEvent.click(within(dialog).getByRole('button', { name: 'Apply' }));
    expect(onChange.mock.calls[0][0]).toEqual([{ modelId: 'b/other', entities: [] }]);
  });

  it('opens expanded at a narrowed model: the entities are ticked, ticking the model makes them included and clears the picks', () => {
    const onChange = renderRows([{ modelId: 'a/shop', entities: ['web'] }]);
    fireEvent.click(screen.getByRole('button', { name: 'Select targets' }));
    const dialog = screen.getByRole('dialog');
    const model = within(dialog).getByRole('checkbox', { name: 'shop' });
    expect(model).not.toBeChecked();
    expect(within(dialog).getByRole('checkbox', { name: 'shop: Web' })).toBeChecked();
    fireEvent.click(model);
    expect(within(dialog).getByRole('checkbox', { name: 'shop: Web' })).toBeDisabled();
    fireEvent.click(within(dialog).getByRole('button', { name: 'Apply' }));
    expect(onChange.mock.calls[0][0]).toEqual([{ modelId: 'a/shop', entities: [] }]);
  });

  it('narrows a model by ticking entities, and drops it when its last entity is unticked', () => {
    const onChange = renderRows([{ modelId: 'a/shop', entities: ['web'] }]);
    fireEvent.click(screen.getByRole('button', { name: 'Select targets' }));
    const dialog = screen.getByRole('dialog');
    fireEvent.click(within(dialog).getByRole('checkbox', { name: 'shop: Queue' }));
    fireEvent.click(within(dialog).getByRole('button', { name: 'Apply' }));
    expect(onChange.mock.calls[0][0]).toEqual([{ modelId: 'a/shop', entities: ['web', 'queue'] }]);
    onChange.mockClear();
    fireEvent.click(screen.getByRole('button', { name: 'Select targets' }));
    fireEvent.click(within(screen.getByRole('dialog')).getByRole('checkbox', { name: 'shop: Web' }));
    fireEvent.click(within(screen.getByRole('dialog')).getByRole('button', { name: 'Apply' }));
    expect(onChange.mock.calls[0][0]).toEqual([]);
  });

  it('lists what is selected on the right, by model, in step with the tree; the x removes a pick', () => {
    const onChange = renderRows([{ modelId: 'a/shop', entities: ['web', 'queue'] }, modelTarget('b/other')]);
    fireEvent.click(screen.getByRole('button', { name: 'Select targets' }));
    const pane = within(screen.getByRole('dialog')).getByTestId('selected-pane');
    expect(within(pane).getByText('Selected (3)')).toBeInTheDocument();
    expect(within(pane).getByText('Web')).toBeInTheDocument();
    expect(within(pane).getByText('All entities')).toBeInTheDocument();
    // removing an entity untoggles it on the left; removing the last one drops the model; All entities removes the model
    fireEvent.click(within(pane).getByRole('button', { name: 'Remove shop: Web' }));
    expect(within(screen.getByRole('dialog')).getByRole('checkbox', { name: 'shop: Web' })).not.toBeChecked();
    fireEvent.click(within(pane).getByRole('button', { name: 'Remove shop: Queue' }));
    expect(within(pane).queryByText('Queue')).not.toBeInTheDocument();
    fireEvent.click(within(pane).getByRole('button', { name: 'Remove other' }));
    expect(within(pane).getByText('Selected (0)')).toBeInTheDocument();
    fireEvent.click(within(screen.getByRole('dialog')).getByRole('button', { name: 'Apply' }));
    expect(onChange.mock.calls[0][0]).toEqual([]);
  });

  it('Cancel keeps the targets', () => {
    const onChange = renderRows([modelTarget('a/shop')]);
    fireEvent.click(screen.getByRole('button', { name: 'Select targets' }));
    fireEvent.click(within(screen.getByRole('dialog')).getByRole('checkbox', { name: 'shop' }));
    fireEvent.click(within(screen.getByRole('dialog')).getByRole('button', { name: 'Cancel' }));
    expect(onChange).not.toHaveBeenCalled();
  });

  it('the cards are not clickable: the modal opens with Select targets, the models that are targets expanded', () => {
    renderRows([modelTarget('a/shop'), modelTarget('b/other')]);
    fireEvent.click(screen.getAllByTestId('maintenance-target')[0]);
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
    expect(screen.getAllByTestId('maintenance-target')[0]).not.toHaveAttribute('role', 'button');
    fireEvent.click(screen.getByRole('button', { name: 'Select targets' }));
    const dialog = screen.getByRole('dialog');
    expect(within(dialog).getByRole('button', { name: 'Collapse shop' })).toBeInTheDocument();
    expect(within(dialog).getByRole('button', { name: 'Collapse other' })).toBeInTheDocument();
    expect(within(dialog).getByRole('checkbox', { name: 'shop: Web' })).toBeInTheDocument();
  });
});
