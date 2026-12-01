import { modelTabOf, overviewUrl } from './models';

describe('overviewUrl', () => {
  it('passes the datasource and the model, escaped', () => {
    expect(overviewUrl('ds1', '/subscriptions/x/healthmodels/shop')).toBe(
      '/d/azxmod-healthmodels-model?var-ds=ds1&var-model=%2Fsubscriptions%2Fx%2Fhealthmodels%2Fshop'
    );
  });
});

describe('modelTabOf', () => {
  it('reads the tab from the URL parameter', () => {
    expect(modelTabOf('commitments')).toBe('commitments');
    expect(modelTabOf('maintenance')).toBe('maintenance');
    expect(modelTabOf('alerts')).toBe('alerts');
    expect(modelTabOf('settings')).toBe('settings');
  });
  it('opens the Graph without a parameter or with an unknown one', () => {
    expect(modelTabOf(null)).toBe('graph');
    expect(modelTabOf('')).toBe('graph');
    expect(modelTabOf('other')).toBe('graph');
  });
});
