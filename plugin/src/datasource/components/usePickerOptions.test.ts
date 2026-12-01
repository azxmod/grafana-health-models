import { act, renderHook, waitFor } from '@testing-library/react';
import { DataQueryResponse, FieldType, toDataFrame } from '@grafana/data';
import { Subject } from 'rxjs';

import { OptionsSource } from '../options';
import { HealthModelQuery } from '../types';
import { usePickerOptions } from './usePickerOptions';

jest.mock('@grafana/runtime', () => ({
  ...jest.requireActual('@grafana/runtime'),
  getTemplateSrv: () => ({
    replace: (t?: string) => t ?? '',
    getVariables: () => [{ name: 'entity', type: 'query' }],
  }),
}));

const list = (...names: string[]) => ({
  data: [
    toDataFrame({
      fields: [
        { name: 'text', type: FieldType.string, values: names },
        { name: 'value', type: FieldType.string, values: names },
      ],
    }),
  ],
});

/** A datasource whose answers the test sends, per model, whenever it likes. */
function source() {
  const pending = new Map<string, Subject<DataQueryResponse>>();
  const ds: OptionsSource = {
    uid: 'ds',
    query: (r) => {
      const s = new Subject<DataQueryResponse>();
      pending.set(r.targets[0].modelId!, s);
      return s;
    },
  };
  const answer = (model: string, res: DataQueryResponse) =>
    act(async () => {
      pending.get(model)!.next(res);
      pending.get(model)!.complete();
    });
  return { ds, pending, answer };
}

const variable = { value: '$entity', label: '$entity', group: 'Variables' };

describe('usePickerOptions', () => {
  it('shows the list for the current model only: a late answer for the previous one is dropped', async () => {
    const { ds, pending, answer } = source();
    const { result, rerender } = renderHook((q: HealthModelQuery) => usePickerOptions(ds, 'entity', q), {
      initialProps: { refId: 'A', modelId: 'shop' },
    });
    expect(result.current).toEqual({ options: [variable], error: undefined, loading: true });

    // The model changes before the first list arrives; the second answers first
    rerender({ refId: 'A', modelId: 'payments' });
    await waitFor(() => expect(pending.has('payments')).toBe(true));
    await answer('payments', list('gateway'));
    expect(result.current.loading).toBe(false);
    expect(result.current.options).toEqual([{ value: 'gateway' }, variable]);

    await answer('shop', list('checkout'));
    expect(result.current.options).toEqual([{ value: 'gateway' }, variable]);
  });

  it("offers only the variables while the next model's list loads, not the previous list or its error", async () => {
    const { ds, pending, answer } = source();
    const { result, rerender } = renderHook((q: HealthModelQuery) => usePickerOptions(ds, 'entity', q), {
      initialProps: { refId: 'A', modelId: 'shop', entity: 'checkout' },
    });
    await waitFor(() => expect(pending.has('shop')).toBe(true));
    await answer('shop', { data: [], errors: [{ message: 'forbidden' }] });
    expect(result.current.error).toBe('forbidden');

    rerender({ refId: 'A', modelId: 'payments', entity: 'checkout' });
    // The stored value stays and shows, though no list has it
    expect(result.current).toEqual({ options: [{ value: 'checkout' }, variable], error: undefined, loading: true });
  });

  it('keeps the same options array across re-renders', async () => {
    const { ds, pending, answer } = source();
    const { result, rerender } = renderHook((q: HealthModelQuery) => usePickerOptions(ds, 'entity', q), {
      initialProps: { refId: 'A', modelId: 'shop' },
    });
    await waitFor(() => expect(pending.has('shop')).toBe(true));
    await answer('shop', list('checkout'));
    const before = result.current.options;
    rerender({ refId: 'A', modelId: 'shop' });
    expect(result.current.options).toBe(before);
  });
});
