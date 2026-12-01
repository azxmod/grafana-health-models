import { catalogOf, tabHint } from './resourceTypes';

// The same cases as TestCatalogOf in pkg/engine/healthmodels/resourcetypes
describe('catalogOf', () => {
  const cases: Record<string, string> = {
    'Microsoft.Web/sites': 'azure',
    'microsoft.sql/servers/databases': 'azure',
    'Datadog.Observability/monitors': 'azure',
    'contoso.shop/basket': 'azure',
    'AWS::Lambda::Function': 'aws',
    'aws::s3::bucket': 'aws',
    'compute.googleapis.com/Instance': 'gcp',
    'Storage.GoogleAPIs.com/Bucket': 'gcp',
    'shop/basket': 'custom',
    'queue-worker': 'custom',
    'Microsoft.Web': 'custom',
    'Microsoft.Web/': 'custom',
    'Foo::Bar': 'custom',
    '': 'custom',
    ' Microsoft.Cache/redis ': 'azure',
    'my shop.x/y': 'custom',
    'custom/aws/Lambda': 'custom',
    'container.googleapis.com/Cluster/nodePools': 'gcp',
  };
  it.each(Object.entries(cases))('%j is %s', (type, want) => {
    expect(catalogOf(type)).toBe(want);
  });
});

describe('tabHint', () => {
  it('names the right tab', () => {
    expect(tabHint('Microsoft.Web/sites')).toBe('an Azure type: edit it in the Azure catalog');
    expect(tabHint('AWS::S3::Bucket')).toBe('an AWS type: edit it in the AWS catalog');
    expect(tabHint('run.googleapis.com/Service')).toBe('a GCP type: edit it in the GCP catalog');
    expect(tabHint('shop/x')).toBe('a custom type: edit it in the Custom catalog');
  });
});
