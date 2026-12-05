import { effective, followText, laterChange, lastChangeText, missingEntities, modelEntry, roleIn } from './models';
import { stepTrail, modelIdOf, modelUrl, pickedFor, trailOf } from './routes';
import { ownDefaultCopy } from './ownDefault';

describe('model settings', () => {
  it('fills in the defaults', () => {
    expect(effective(undefined)).toEqual({ alertsSource: 'azure', notifications: true });
    expect(effective({ alertsSource: 'Grafana', notifications: true })).toEqual({
      alertsSource: 'grafana',
      notifications: true,
    });
  });

  it("links to the model's page, the ID encoded, on the tab and entity named", () => {
    expect(modelUrl('custom/online-shop')).toBe('/a/azxmod-healthmodels-app/models/custom%2Fonline-shop');
    expect(modelUrl('custom/online-shop', 'graph', 'web')).toBe(
      '/a/azxmod-healthmodels-app/models/custom%2Fonline-shop?entity=web'
    );
    expect(modelUrl('custom/online-shop', 'commitments')).toBe(
      '/a/azxmod-healthmodels-app/models/custom%2Fonline-shop?tab=commitments'
    );
  });
});

describe("the viewer's models", () => {
  const shop = { owner: '1', subscriptions: { '2': { kind: 'assigned' as const, entities: ['storage', 'cache'] } } };
  it("finds the viewer's role in a model through their teams", () => {
    expect(roleIn(shop, ['1', '2'])).toBe('owner');
    expect(roleIn(shop, ['2'])).toBe('subscribed');
    expect(roleIn(shop, ['3'])).toBeUndefined();
    expect(roleIn({}, ['1'])).toBeUndefined();
    expect(modelEntry({ 'custom/shop': shop }, 'Custom/Shop')).toBe(shop);
    expect(modelEntry(undefined, 'custom/shop')).toEqual({});
  });

  it('flags responsible entities a model no longer has', () => {
    expect(missingEntities(['checkout', 'gone'], ['checkout', 'web'])).toEqual(['gone']);
    expect(missingEntities(['gone'], undefined)).toEqual([]);
  });

  it("reads the browser's copy of the own default model", () => {
    window.localStorage.setItem('azxmod-healthmodels-own-default-model', 'custom/shop');
    expect(ownDefaultCopy()).toBe('custom/shop');
    window.localStorage.removeItem('azxmod-healthmodels-own-default-model');
    expect(ownDefaultCopy()).toBeUndefined();
  });
});

describe('model problems and changes', () => {
  it('says who changed what', () => {
    expect(lastChangeText(undefined)).toBeUndefined();
    expect(lastChangeText({ by: 'admin', at: '2026-11-01T19:58:00', what: 'notifications off' })).toMatch(
      /^notifications off by admin, 1 Nov 19:58$/
    );
  });

  it('picks the later of the settings change and the owner change', () => {
    const a = { by: 'a', at: '2026-11-01T10:00:00Z', what: 'subscriptions' };
    const b = { by: 'b', at: '2026-11-02T10:00:00Z', what: 'owner removed' };
    expect(laterChange(a, b)).toBe(b);
    expect(laterChange(b, a)).toBe(b);
    expect(laterChange(a, undefined)).toBe(a);
    expect(laterChange(undefined, b)).toBe(b);
    expect(laterChange(undefined, undefined)).toBeUndefined();
  });
});

describe('followText', () => {
  it('says what a copy covers, its filter and its own channel', () => {
    expect(followText({ kind: 'following', entities: [], all: true })).toBe('All entities');
    expect(
      followText({ kind: 'following', entities: ['web', 'cache'], filter: 'unhealthy', channel: '19:x' }, (id) =>
        id.toUpperCase()
      )
    ).toBe('WEB, CACHE \u00b7 Unhealthy only \u00b7 own channel');
    expect(followText({ kind: 'following', entities: ['web'], filter: 'commitments' })).toBe(
      'web \u00b7 Commitments only'
    );
  });
});

describe('pickedFor', () => {
  it("picks the alert's entity, and nothing for the model's own root, by the last segment of the ID as the card does", () => {
    expect(pickedFor('custom/online-shop', 'web')).toBe('web');
    expect(pickedFor('custom/online-shop', 'online-shop')).toBeUndefined();
    expect(pickedFor('custom/online-shop', 'Online-Shop')).toBeUndefined();
    // an Azure model: the root is named like the resource, whatever the display name says
    expect(pickedFor('/subscriptions/0/providers/Microsoft.CloudHealth/healthmodels/shop', 'shop')).toBeUndefined();
    expect(pickedFor('/subscriptions/0/providers/Microsoft.CloudHealth/healthmodels/shop', 'Shop display')).toBe(
      'Shop display'
    );
    expect(pickedFor('custom/online-shop', undefined)).toBeUndefined();
  });
});

describe('the model page address', () => {
  it('lands on the Graph, the default tab, whatever links to it: no tab parameter, none of the old ones', () => {
    for (const url of [modelUrl('custom/m'), modelUrl('custom/m', 'graph'), modelUrl('custom/m', undefined, 'e')]) {
      expect(url).not.toMatch(/tab=|modelTab=|drawer=|models\?model=/);
    }
    expect(modelUrl('custom/m', 'settings')).toContain('?tab=settings');
  });
});

describe('the trail', () => {
  it('reads from= in the address, oldest first, at most TRAIL_MAX', () => {
    const p = new URLSearchParams('from=a~A&from=b&from=c~C~ce&from=d~D');
    expect(trailOf(p)).toEqual([
      { modelId: 'c', via: 'C', entity: 'ce' },
      { modelId: 'd', via: 'D', entity: undefined },
    ]);
  });
  it('extends and keeps the newest steps, two', () => {
    const t = stepTrail([{ modelId: 'a' }, { modelId: 'b' }], { modelId: 'c', via: 'C' }, 'd');
    expect(t.map((s) => s.modelId)).toEqual(['b', 'c']);
    expect(stepTrail([], { modelId: 'a' }, 'b')).toEqual([{ modelId: 'a' }]);
  });
  it('cuts the trail at a model already in it, so going up to where you came from does not grow it', () => {
    // chat, commitments, and back to chat is just chat: the trail on commitments is [chat]; the step to chat leaves it empty
    expect(stepTrail([{ modelId: 'chat', via: 'Chat' }], { modelId: 'commitments', via: 'Chat' }, 'chat')).toEqual([]);
    // two steps back
    const t = [{ modelId: 'a' }, { modelId: 'b' }];
    expect(stepTrail(t, { modelId: 'c' }, 'a')).toEqual([]);
    expect(stepTrail(t, { modelId: 'c' }, 'b')).toEqual([{ modelId: 'a' }]);
  });
  it('writes a model ID with a ~ or a % and reads it back', () => {
    const id = '/subscriptions/s~1/healthmodels/a%20b';
    const url = modelUrl('m', 'graph', undefined, [{ modelId: id, via: 'V' }]);
    expect(trailOf(new URL(url, 'http://h').searchParams)).toEqual([{ modelId: id, via: 'V', entity: undefined }]);
  });
  it('is written into the page address, a title or entity with a ~ escaped', () => {
    expect(modelUrl('m', 'graph', 'e', [{ modelId: 'x', via: 'X y' }])).toContain('?entity=e&from=x%7EX+y');
    const url = modelUrl('m', 'graph', undefined, [{ modelId: 'x', via: 'a~b', entity: 'e~f|g' }]);
    expect(trailOf(new URL(url, 'http://h').searchParams)).toEqual([{ modelId: 'x', via: 'a~b', entity: 'e~f|g' }]);
  });
});

describe('modelIdOf', () => {
  // The router has decoded the page's address once and left each / of the ID as %2F
  const arrives = (id: string) => encodeURIComponent(id).replace(/%2F/gi, '%2F');
  const routed = (id: string) => decodeURIComponent(arrives(id)).replace(/\//g, '%2F');
  it.each([
    'custom/online-shop',
    'a|b c',
    '100%',
    '50%25 off',
    '/subscriptions/00000000-0000-0000-0000-000000000000/resourceGroups/rg/providers/Microsoft.CloudHealth/healthmodels/hm',
  ])('gives %s back', (id) => {
    expect(modelIdOf(routed(id))).toBe(id);
  });
  it('does not throw on a malformed sequence', () => {
    expect(modelIdOf('100%zz')).toBe('100%zz');
    expect(modelIdOf(undefined)).toBe('');
  });
});
