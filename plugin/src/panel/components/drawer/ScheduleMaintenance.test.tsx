import React from 'react';
import { fireEvent, render, screen } from '@testing-library/react';

jest.mock('@grafana/runtime', () => ({ config: { bootData: { user: { timezone: 'utc' } } } }));

import { canScheduleMaintenance, maintenanceUntilText } from '../../maintenance';
import { ScheduleMaintenance } from './ScheduleMaintenance';

describe('ScheduleMaintenance', () => {
  test.each(['Editor', 'Admin'])('is a button for an %s that switches the drawer to the form', (role) => {
    const onClick = jest.fn();
    render(<ScheduleMaintenance role={role} onClick={onClick} />);
    fireEvent.click(screen.getByRole('button', { name: /Schedule maintenance/ }));
    expect(onClick).toHaveBeenCalledTimes(1);
  });

  test.each(['Viewer', 'None', undefined])('is not shown to %s', (role) => {
    render(<ScheduleMaintenance role={role} onClick={jest.fn()} />);
    expect(screen.queryByRole('button')).not.toBeInTheDocument();
    expect(canScheduleMaintenance(role)).toBe(false);
  });

  test('the end is worded for the card and the drawer', () => {
    // In the user's time zone, in Grafana's date format
    expect(maintenanceUntilText(Date.parse('2026-10-25T14:00:00Z'))).toBe('In maintenance until 2026-10-25 14:00:00');
  });
});
