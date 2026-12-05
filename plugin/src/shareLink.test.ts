import { config } from '@grafana/runtime';

import { copyShareLink, fullAddress, sharePath } from './shareLink';

jest.mock('@grafana/runtime', () => ({
  config: { appSubUrl: '', appUrl: 'http://grafana.test/', namespace: 'default', bootData: { user: { orgId: 1 } } },
  getBackendSrv: jest.fn(),
}));

describe('sharePath', () => {
  it('is the model alone, its ID in one encoded segment', () => {
    expect(sharePath('custom/online-shop', new URLSearchParams())).toBe(
      'a/azxmod-healthmodels-app/models/custom%2Fonline-shop'
    );
  });
  it('keeps the tab, the picked entity and the Alerts view and filters', () => {
    const p = new URLSearchParams('tab=alerts&alertView=history&alertQ=web&alertSeverity=Sev1');
    expect(sharePath('custom/a', p)).toBe(
      'a/azxmod-healthmodels-app/models/custom%2Fa?tab=alerts&alertView=history&alertQ=web&alertSeverity=Sev1'
    );
    expect(sharePath('custom/a', new URLSearchParams('entity=checkout'))).toContain('?entity=checkout');
  });
  it('leaves the trail out', () => {
    const p = new URLSearchParams('entity=x&from=custom%2Fb~web&from=custom%2Fc~db');
    expect(sharePath('custom/a', p)).toBe('a/azxmod-healthmodels-app/models/custom%2Fa?entity=x');
  });
});

describe('copyShareLink', () => {
  const writeText = jest.fn();
  beforeEach(() => {
    writeText.mockReset().mockResolvedValue(undefined);
    Object.assign(navigator, { clipboard: { writeText } });
  });

  it('copies the short link', async () => {
    const r = await copyShareLink('a/x', async () => 'http://grafana.test/goto/s1?orgId=1');
    expect(writeText).toHaveBeenCalledWith('http://grafana.test/goto/s1?orgId=1');
    expect(r).toMatchObject({ short: true, manual: false, why: undefined });
  });

  it('copies the full address, sub-path included, when the API rejects', async () => {
    (config as { appSubUrl: string }).appSubUrl = '/grafana';
    expect(fullAddress('a/x?tab=alerts')).toBe(`${window.location.origin}/grafana/a/x?tab=alerts`);
    const r = await copyShareLink('a/x?tab=alerts', async () => {
      throw { status: 403, data: { message: 'forbidden' } };
    });
    (config as { appSubUrl: string }).appSubUrl = '';
    expect(writeText).toHaveBeenCalledWith(`${window.location.origin}/grafana/a/x?tab=alerts`);
    expect(r).toMatchObject({ short: false, why: 'forbidden', manual: false });
  });

  it('asks for a manual copy when the clipboard is blocked as well', async () => {
    writeText.mockRejectedValue(new Error('blocked'));
    document.execCommand = jest.fn().mockReturnValue(false);
    const r = await copyShareLink('a/x', async () => 'http://grafana.test/goto/s1');
    expect(r).toMatchObject({ url: 'http://grafana.test/goto/s1', manual: true });
  });
});
