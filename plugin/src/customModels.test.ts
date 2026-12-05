import { customNameOf, validationErrors, yamlName } from './customModels';

describe('yamlName', () => {
  it('reads the name at the top level', () => {
    expect(yamlName('apiVersion: x\nkind: HealthModel\nname: shop\nentities:\n  - name: shop\n')).toBe('shop');
    expect(yamlName('name: "shop"  # the shop\n')).toBe('shop');
    expect(yamlName("name: 'my-shop'\n")).toBe('my-shop');
  });

  it('ignores a name that is nested or a list item', () => {
    expect(yamlName('entities:\n  - name: shop\n    name: other\n')).toBeUndefined();
    expect(yamlName('kind: HealthModel\n')).toBeUndefined();
    expect(yamlName('name:\n')).toBeUndefined();
  });
});

describe('customNameOf', () => {
  it('is the name of a custom model and nothing for another source', () => {
    expect(customNameOf('custom/shop')).toBe('shop');
    expect(customNameOf('/subscriptions/a/healthmodels/b')).toBeUndefined();
  });
});

describe('validationErrors', () => {
  it("lists the parser's errors of a 400 only", () => {
    expect(validationErrors({ status: 400, data: { errors: ['a.yaml:3: x', 'a.yaml:5: y'] } })).toHaveLength(2);
    expect(validationErrors({ status: 409, data: { errors: ['x'] } })).toEqual([]);
    expect(validationErrors(new Error('boom'))).toEqual([]);
  });
});
