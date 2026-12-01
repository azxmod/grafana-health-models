import React from 'react';
import { render, screen, waitFor } from '@testing-library/react';

import { NAME_PLACEHOLDER, rememberModelNames, useModelName, useModelNames } from './modelNames';
import { readModelName } from './components/AppConfig/status';

jest.mock('./components/AppConfig/status', () => ({ readModelName: jest.fn() }));

const read = readModelName as jest.Mock;

function Names({ ids }: { ids: string[] }) {
  return <div data-testid="names">{useModelNames('ds', ids).join('|')}</div>;
}

function One({ id, ds, noSource }: { id: string; ds?: string; noSource?: boolean }) {
  return <div data-testid="one">{useModelName(ds, id, noSource)}</div>;
}

describe('model names', () => {
  beforeEach(() => read.mockReset());

  it('shows the placeholder while a name is read, then the name', async () => {
    let done: (n: string) => void = () => undefined;
    read.mockReturnValue(new Promise<string>((r) => (done = r)));
    render(<Names ids={['/m/one']} />);
    expect(screen.getByTestId('names').textContent).toBe(NAME_PLACEHOLDER);
    done('One');
    await waitFor(() => expect(screen.getByTestId('names').textContent).toBe('One'));
  });

  it('shows the ID only when no source names the model', async () => {
    read.mockResolvedValue('');
    render(<Names ids={['/m/lost']} />);
    await waitFor(() => expect(screen.getByTestId('names').textContent).toBe('/m/lost'));
  });

  it('takes a remembered name at once', () => {
    rememberModelNames([{ id: '/m/known', name: 'Known' }]);
    render(<Names ids={['/m/known']} />);
    expect(screen.getByTestId('names').textContent).toBe('Known');
    expect(read).not.toHaveBeenCalled();
  });

  it('a single name is the ID once it is known there is no datasource', () => {
    render(<One id="/m/nowhere" noSource />);
    expect(screen.getByTestId('one').textContent).toBe('/m/nowhere');
  });

  it('a single name is the placeholder until the datasource is known', () => {
    render(<One id="/m/other" />);
    expect(screen.getByTestId('one').textContent).toBe(NAME_PLACEHOLDER);
  });
});
