import { DataQueryRequest, FieldType, toDataFrame, TypedVariableModel } from '@grafana/data';
import { of, throwError } from 'rxjs';

import {
  frameOptions,
  listQuery,
  loadOptions,
  MODEL_LIST_TTL_MS,
  OptionsSource,
  resolved,
  Templates,
  variableOptions,
  withValue,
} from './options';
import { HealthModelQuery } from './types';

const MODEL = '/subscriptions/0000/resourceGroups/rg/providers/Microsoft.CloudHealth/healthmodels/online-shop';

/** A template service with $modelId, $entity and a datasource variable $ds; other variables stay as they are. */
function templates(values: Record<string, string> = { modelId: MODEL, entity: 'checkout' }): Templates {
  return {
    replace: (t?: string) => (t ?? '').replace(/\$(\w+)|\$\{(\w+)\}/g, (m, a, b) => values[a ?? b] ?? m),
    getVariables: () =>
      [
        { name: 'ds', type: 'datasource' },
        { name: 'modelId', type: 'query' },
        { name: 'entity', type: 'query' },
      ] as unknown as TypedVariableModel[],
  };
}

const list = (text: string[], value: string[]) =>
  toDataFrame({
    name: 'options',
    fields: [
      { name: 'text', type: FieldType.string, values: text },
      { name: 'value', type: FieldType.string, values: value },
    ],
  });

let sources = 0;

/** A datasource answering with respond; its own uid, so the model list cache doesn't carry over between tests. */
function source(respond: (t: HealthModelQuery) => ReturnType<OptionsSource['query']>) {
  const requests: Array<DataQueryRequest<HealthModelQuery>> = [];
  const ds: OptionsSource = {
    uid: `ds-${++sources}`,
    query: (r) => {
      requests.push(r);
      return respond(r.targets[0]);
    },
  };
  return { ds, requests };
}

describe('resolved', () => {
  it('interpolates, and gives nothing for empty values and unknown variables', () => {
    expect(resolved('$modelId', templates())).toBe(MODEL);
    expect(resolved('${modelId}', templates())).toBe(MODEL);
    expect(resolved(MODEL, templates())).toBe(MODEL);
    expect(resolved('', templates())).toBeUndefined();
    expect(resolved('$other', templates())).toBeUndefined();
  });
});

describe('listQuery', () => {
  it('lists models without dependencies', () => {
    expect(listQuery('modelId', { refId: 'A' }, templates())).toEqual({ refId: 'A-modelId', queryType: 'modelList' });
  });

  it('lists entities of the interpolated model, none without one', () => {
    expect(listQuery('entity', { refId: 'A', modelId: '$modelId' }, templates())).toEqual({
      refId: 'A-entity',
      queryType: 'entityList',
      modelId: MODEL,
    });
    expect(listQuery('entity', { refId: 'A' }, templates())).toBeUndefined();
    expect(listQuery('entity', { refId: 'A', modelId: '$unknown' }, templates())).toBeUndefined();
  });

  it('lists signals of the interpolated model and entity, none until both are set', () => {
    const q = { refId: 'B', modelId: '$modelId', entity: '$entity' };
    expect(listQuery('signal', q, templates())).toEqual({
      refId: 'B-signal',
      queryType: 'signalList',
      modelId: MODEL,
      entity: 'checkout',
    });
    expect(listQuery('signal', { ...q, entity: undefined }, templates())).toBeUndefined();
  });
});

describe('frameOptions', () => {
  it('shows the text and stores the value', () => {
    expect(frameOptions([list(['Online shop', 'same'], [MODEL, 'same'])])).toEqual([
      { value: MODEL, label: 'Online shop', description: MODEL },
      { value: 'same' },
    ]);
    expect(frameOptions([])).toEqual([]);
  });

  it("shows a frame's descriptions (the models' types) instead of the value", () => {
    const frame = toDataFrame({
      fields: [
        { name: 'text', values: ['Online shop', 'shop'] },
        { name: 'value', values: [MODEL, 'custom/shop'] },
        { name: 'description', values: ['Azure Monitor', 'Custom'] },
      ],
    });
    expect(frameOptions([frame])).toEqual([
      { value: MODEL, label: 'Online shop', description: 'Azure Monitor' },
      { value: 'custom/shop', label: 'shop', description: 'Custom' },
    ]);
  });
});

describe('withValue', () => {
  it('adds a value the options lack (a custom value or a variable), once', () => {
    const options = [{ value: 'checkout', label: 'Checkout' }];
    expect(withValue(options, 'checkout')).toBe(options);
    expect(withValue(options, '$entity')).toEqual([{ value: '$entity' }, ...options]);
    expect(withValue(options, undefined)).toBe(options);
  });
});

describe('variableOptions', () => {
  it("offers the dashboard's variables as $name, not datasource variables", () => {
    expect(variableOptions(templates())).toEqual([
      { value: '$modelId', label: '$modelId', group: 'Variables' },
      { value: '$entity', label: '$entity', group: 'Variables' },
    ]);
  });
});

describe('loadOptions', () => {
  it('queries the list, hidden from the inspector, with a request ID per editor', async () => {
    const { ds, requests } = source(() => of({ data: [list(['Checkout'], ['checkout'])] }));
    const r = await loadOptions(ds, 'entity', { refId: 'A', modelId: '$modelId' }, templates(), '«r1»');
    expect(r).toEqual({ options: [{ value: 'checkout', label: 'Checkout', description: 'checkout' }] });
    expect(requests[0].targets).toEqual([{ refId: 'A-entity', queryType: 'entityList', modelId: MODEL }]);
    expect(requests[0].hideFromInspector).toBe(true);
    expect(requests[0].requestId).toBe('azxmod-healthmodels-r1-A-entity');
  });

  it("doesn't query while a dependency is unset or an unresolved variable", async () => {
    const { ds, requests } = source(() => of({ data: [] }));
    const r = await loadOptions(ds, 'signal', { refId: 'A', modelId: '$modelId', entity: '$nope' }, templates());
    expect(r).toEqual({ options: [] });
    expect(requests).toHaveLength(0);
  });

  it('gives the error when the list fails', async () => {
    const failing = source(() => of({ data: [], errors: [{ message: 'model not found' }] }));
    expect(await loadOptions(failing.ds, 'entity', { refId: 'A', modelId: MODEL }, templates())).toEqual({
      options: [],
      error: 'model not found',
    });
    const throwing = source(() => throwError(() => ({ message: 'forbidden' })));
    expect(await loadOptions(throwing.ds, 'modelId', { refId: 'A' }, templates())).toEqual({
      options: [],
      error: 'forbidden',
    });
  });

  it("reuses a datasource's model list for a while, not a failed one, and not other lists", async () => {
    const models = source(() => of({ data: [list(['Online shop'], [MODEL])] }));
    await loadOptions(models.ds, 'modelId', { refId: 'A' }, templates());
    await loadOptions(models.ds, 'modelId', { refId: 'B' }, templates());
    expect(models.requests).toHaveLength(1);
    jest.spyOn(Date, 'now').mockReturnValue(Date.now() + MODEL_LIST_TTL_MS + 1);
    await loadOptions(models.ds, 'modelId', { refId: 'A' }, templates());
    jest.restoreAllMocks();
    expect(models.requests).toHaveLength(2);

    const failing = source(() => throwError(() => new Error('forbidden')));
    await loadOptions(failing.ds, 'modelId', { refId: 'A' }, templates());
    await loadOptions(failing.ds, 'modelId', { refId: 'A' }, templates());
    expect(failing.requests).toHaveLength(2);

    const entities = source(() => of({ data: [] }));
    await loadOptions(entities.ds, 'entity', { refId: 'A', modelId: MODEL }, templates());
    await loadOptions(entities.ds, 'entity', { refId: 'A', modelId: MODEL }, templates());
    expect(entities.requests).toHaveLength(2);
  });
});
