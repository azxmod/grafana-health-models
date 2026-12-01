import React from 'react';
import { render, screen } from '@testing-library/react';

import { FlushTable } from './FlushTable';

describe('FlushTable', () => {
  it('wraps the list it is given', () => {
    render(
      <FlushTable>
        <ul data-testid="list" />
      </FlushTable>
    );
    expect(screen.getByTestId('list').parentElement?.className).toMatch(/css-/);
  });
});
