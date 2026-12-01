import React, { useState } from 'react';
import { fireEvent, render, screen } from '@testing-library/react';

import { When } from './maintenanceResource';
import { Repeat } from './repeat';
import { RepeatRow } from './RepeatRow';

jest.mock('@grafana/runtime', () => ({
  ...jest.requireActual('@grafana/runtime'),
  config: { bootData: { user: { orgRole: 'Editor' } } },
}));

const NOW = Date.parse('2026-11-19T21:00:00Z');

const weekly: Repeat = {
  interval: 1,
  unit: 'week',
  weekdays: [0],
  at: '02:00',
  minutes: 120,
  location: 'Europe/Madrid',
  startsOn: '2026-11-19',
};

/** The row with the state the form keeps for it. */
function Row({ start, running = false }: { start?: Repeat; running?: boolean }) {
  const [repeat, setRepeat] = useState<Repeat | undefined>(start);
  const [when, setWhen] = useState<When>({ from: 'now', to: 'now+1h' });
  return (
    <RepeatRow
      repeat={repeat}
      onRepeat={setRepeat}
      when={when}
      onWhen={setWhen}
      zone="Europe/Madrid"
      now={NOW}
      running={running}
    />
  );
}

describe('RepeatRow', () => {
  it('starts as Once: Starts and for, and where it ends right after', () => {
    render(<Row />);
    expect(screen.getByRole('radio', { name: 'Once', checked: true })).toBeInTheDocument();
    expect(screen.getByText('Starts')).toBeInTheDocument();
    expect(screen.getByText('for')).toBeInTheDocument();
    // one hour from now (22:00 in Madrid): it ends at 23:00 the same day; no line in words
    expect(screen.getByTestId('maintenance-fact')).toHaveTextContent('ends 19 Nov 23:00');
    expect(screen.queryByTestId('repeat-line')).not.toBeInTheDocument();
    expect(screen.queryByLabelText('Repeat interval')).not.toBeInTheDocument();
  });

  it('switches to Every: the number and unit right after it, at, for, the weekdays, Starts on, Ends and the line in words last', () => {
    render(<Row />);
    fireEvent.click(screen.getByRole('radio', { name: 'Every' }));
    expect(screen.getByLabelText('Repeat interval')).toBeInTheDocument();
    expect(screen.getByText('at')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Sun', pressed: true })).toBeInTheDocument();
    expect(screen.getByLabelText('Starts on')).toBeInTheDocument();
    expect(screen.getByText('Ends')).toBeInTheDocument();
    const line = screen.getByTestId('repeat-line');
    expect(line).toHaveTextContent(/^Every Sun 02:00 – 04:00, next: \d+ \w{3} \(/);
    // the line is the last thing in the row
    const all = screen.getByTestId('repeat-row').querySelectorAll('*');
    expect(all[all.length - 1].closest('[data-testid="repeat-line"]')).toBe(line);
  });

  it('toggles weekdays and writes the interval in words', () => {
    render(<Row start={weekly} />);
    fireEvent.click(screen.getByRole('button', { name: 'Mon' }));
    expect(screen.getByTestId('repeat-line')).toHaveTextContent(/^Every Mon, Sun 02:00 – 04:00/);
    fireEvent.change(screen.getByLabelText('Repeat interval'), { target: { value: '2' } });
    expect(screen.getByTestId('repeat-line')).toHaveTextContent(/^Every 2 weeks on Mon, Sun 02:00 – 04:00/);
  });

  it('shows the month lines with Day and The, the unselected one greyed until it is chosen', () => {
    render(<Row start={{ ...weekly, unit: 'month', weekdays: [], daysOfMonth: [15] }} />);
    const day = screen.getByRole('radio', { name: 'Day' });
    const the = screen.getByRole('radio', { name: 'The' });
    expect(day).toBeChecked();
    expect(the).not.toBeChecked();
    expect(screen.getByTestId('repeat-line')).toHaveTextContent(/^Every month, day 15 02:00 – 04:00/);
    fireEvent.click(the);
    expect(the).toBeChecked();
    expect(screen.getByTestId('repeat-line')).toHaveTextContent(/^Every month, first Sun 02:00 – 04:00/);
    expect(screen.getByLabelText('Offset days')).toBeInTheDocument();
    fireEvent.change(screen.getByLabelText('Offset days'), { target: { value: '4' } });
    expect(screen.getByTestId('repeat-line')).toHaveTextContent(/first Sun \+4 days/);
    // and back to the day, with the day it had
    fireEvent.click(day);
    expect(screen.getByTestId('repeat-line')).toHaveTextContent(/^Every month, day 15/);
  });

  it('keeps a running window to its kind', () => {
    render(<Row running />);
    expect(screen.getByRole('radio', { name: 'Every' })).toBeDisabled();
    expect(screen.getByLabelText('Starts')).toHaveAttribute('readonly');
  });

  it('refuses nothing by itself: the form reads the problems from the rule', () => {
    render(<Row start={{ ...weekly, weekdays: [] }} />);
    expect(screen.getByTestId('repeat-line')).toHaveTextContent('no more occurrences');
  });
});
