import { ModelStatus } from '../../components/AppConfig/status';
import { mergeReads } from './reads';

const m = (id: string): ModelStatus => ({ id, name: id.split('/').pop() ?? id }) as ModelStatus;

describe('mergeReads', () => {
  it('lists every tenant’s models, a custom model once', () => {
    const { models, error } = mergeReads([
      { dsUid: 'a', dsName: 'Contoso', models: [m('/subscriptions/1/x/hm-a'), m('custom/shop')] },
      { dsUid: 'b', dsName: 'Fabrikam', models: [m('/subscriptions/2/x/hm-b'), m('custom/shop')] },
    ]);
    expect(models.map((x) => `${x.dsName}:${x.status.name}`)).toEqual([
      'Contoso:hm-a',
      'Contoso:shop',
      'Fabrikam:hm-b',
    ]);
    expect(error).toBeUndefined();
  });

  it('lists a model that two datasources see once, from the owner: the provisioned datasource, then by UID', () => {
    const { models } = mergeReads([
      { dsUid: 'b', dsName: 'Second', models: [m('/subscriptions/1/x/hm-a'), m('/subscriptions/2/x/hm-b')] },
      { dsUid: 'azxmod-healthmodels-datasource', dsName: 'Main', models: [m('/subscriptions/1/x/HM-A')] },
    ]);
    expect(models.map((x) => `${x.dsName}:${x.status.name}`)).toEqual(['Main:HM-A', 'Second:hm-b']);
  });

  it('leaves out a failed tenant, and fails only when all do', () => {
    const one = mergeReads([
      { dsUid: 'a', dsName: 'Contoso', error: 'forbidden' },
      { dsUid: 'b', dsName: 'Fabrikam', models: [m('custom/shop')] },
    ]);
    expect(one.models).toHaveLength(1);
    expect(mergeReads([{ dsUid: 'a', dsName: 'Contoso', error: 'forbidden' }]).error).toBe('forbidden');
  });
});

describe('mergeReads over the reads of each source', () => {
  const reads = (azure: object, custom: object) => [
    { dsUid: 'a', dsName: 'Contoso', source: 'Azure Monitor health models', ...azure },
    { dsUid: 'a', dsName: 'Contoso', source: 'Custom health models', ...custom },
  ];

  it("lists the models of every source, in the reads' order", () => {
    const r = mergeReads(reads({ models: [m('/x/hm-a')] }, { models: [m('custom/shop')] }));
    expect(r.models.map((x) => x.status.name)).toEqual(['hm-a', 'shop']);
  });

  it('leaves out a failed source, and names the sources in an error only when all failed', () => {
    const one = mergeReads(reads({ error: 'forbidden' }, { models: [m('custom/shop')] }));
    expect(one.models).toHaveLength(1);
    const all = mergeReads(reads({ error: 'forbidden' }, { error: 'broken' }));
    expect(all.error).toBe('Azure Monitor health models: forbidden\nCustom health models: broken');
  });

  it('shows a custom model once across datasources, from the first', () => {
    const r = mergeReads([
      { dsUid: 'a', dsName: 'Contoso', source: 'Custom health models', models: [m('custom/shop')] },
      { dsUid: 'b', dsName: 'Fabrikam', source: 'Custom health models', models: [m('custom/shop')] },
    ]);
    expect(r.models.map((x) => x.dsName)).toEqual(['Contoso']);
  });
});
