import { DiagLine } from '../../diagnostics';
import { where } from './DiagnosticsList';

const line = (over: Partial<DiagLine>): DiagLine => ({
  id: 'x',
  area: 'entities',
  severity: 'info',
  what: 'x',
  ...over,
});

describe('where', () => {
  it('names the model and its entity, once when they are the same', () => {
    expect(where(line({ modelName: 'example-shop', entity: 'Checkout' }))).toBe('example-shop / Checkout');
    expect(where(line({ modelName: 'example-shop-payments', entity: 'example-shop-payments' }))).toBe(
      'example-shop-payments'
    );
    expect(where(line({ modelName: 'example-shop' }))).toBe('example-shop');
    expect(where(line({}))).toBe('');
  });

  it('is the line of the settings file when the line has one', () => {
    expect(where(line({ where: 'settings.yaml:21', model: '/m/1', modelName: 'example-shop' }))).toBe(
      'settings.yaml:21'
    );
  });
});
