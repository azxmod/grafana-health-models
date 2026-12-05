import React from 'react';
import { render as rtlRender, screen } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';

import { GraphNode } from '../../types';
import { DetailsSection } from './DetailsSection';

const render = (ui: React.ReactElement) => rtlRender(<MemoryRouter>{ui}</MemoryRouter>);

const payments: GraphNode = {
  id: 'payments',
  title: 'Payments',
  state: 'Healthy',
  nestedModel: 'example-shop-payments-id',
  nestedModelName: 'example-shop-payments',
};

describe('DetailsSection', () => {
  test('a nested model entity shows the links to its entities, not a model name', () => {
    render(<DetailsSection entity={payments} nestedUrl="/d/overview?var-model=x" />);

    expect(screen.getByText('Entities')).toBeInTheDocument();
    expect(screen.queryByText('example-shop-payments')).not.toBeInTheDocument();
    expect(screen.queryByText(/None selected/)).not.toBeInTheDocument();
    expect(screen.queryByText(/Entity:/)).not.toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'View graph' })).toHaveAttribute('href', '/d/overview?var-model=x');
  });

  test('names the nested entity when the card points at one', () => {
    render(<DetailsSection entity={{ ...payments, nestedEntity: 'gateway' }} nestedUrl="/d/overview" />);

    expect(screen.getByText('Entity: gateway')).toBeInTheDocument();
  });

  test('has no Entities row without a nested model', () => {
    render(<DetailsSection entity={{ ...payments, nestedModel: undefined }} />);

    expect(screen.queryByText('Entities')).not.toBeInTheDocument();
  });
});
