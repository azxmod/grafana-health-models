import React from 'react';
import { render, screen } from '@testing-library/react';

import { ModelMaintenance } from './ModelMaintenance';

jest.mock('../Maintenance/WindowList', () => ({ WindowList: () => <div>list</div> }));

const actions = { busy: false, onEdit: jest.fn(), onEnd: jest.fn(), onDelete: jest.fn(), onRemove: jest.fn() };

describe('ModelMaintenance', () => {
  it('says nothing is scheduled and schedules from its button', () => {
    const onSchedule = jest.fn();
    render(<ModelMaintenance id="m" name="m" windows={[]} actions={actions} onSchedule={onSchedule} />);
    expect(screen.getByText('Nothing is scheduled.')).toBeInTheDocument();
    screen.getByRole('button', { name: 'Schedule maintenance' }).click();
    expect(onSchedule).toHaveBeenCalled();
  });

  it('has the views Scheduled and Past', () => {
    render(<ModelMaintenance id="m" name="m" windows={[]} actions={actions} onSchedule={jest.fn()} />);
    screen.getByRole('radio', { name: 'Past' }).click();
    expect(screen.getByText(/No window ended in the last/)).toBeInTheDocument();
  });
});
