import { parseTeamsChannel, teamsChannelId } from './teamsChannel';

describe('teamsChannelId', () => {
  it('takes the ID out of a channel link', () => {
    expect(
      teamsChannelId(
        'https://teams.microsoft.com/l/channel/19%3A0123456789abcdef0123456789abcdef%40thread.tacv2/Alerts?groupId=00000000-0000-0000-0000-000000000002&tenantId=aaaabbbb-0000-cccc-1111-dddd2222eeee'
      )
    ).toBe('19:0123456789abcdef0123456789abcdef@thread.tacv2');
  });

  it('keeps an ID as it is', () => {
    expect(teamsChannelId(' 19:0123456789abcdef0123456789abcdef@thread.tacv2 ')).toBe(
      '19:0123456789abcdef0123456789abcdef@thread.tacv2'
    );
  });

  it('leaves an empty value empty', () => {
    expect(teamsChannelId('')).toBe('');
  });
});

describe('parseTeamsChannel', () => {
  const id = '19:0123456789abcdef0123456789abcdef@thread.tacv2';
  const encoded = '19%3A0123456789abcdef0123456789abcdef%40thread.tacv2';

  it('takes both link hosts, an encoded link and a bare ID', () => {
    expect(parseTeamsChannel(`https://teams.microsoft.com/l/channel/${encoded}/Alerts?groupId=1`)).toEqual({ id });
    expect(parseTeamsChannel(`https://teams.cloud.microsoft/l/channel/${encoded}/Alerts`)).toEqual({ id });
    expect(parseTeamsChannel(` ${id} `)).toEqual({ id });
  });

  it('takes nothing as no channel', () => {
    expect(parseTeamsChannel('  ')).toEqual({ id: '' });
  });

  it('refuses garbage, other hosts and other links', () => {
    for (const v of [
      'hello',
      '19:abc',
      'https://example.com/l/channel/19%3Aa%40thread.tacv2/x',
      'https://teams.microsoft.com/l/team/19%3Aa%40thread.tacv2/x',
      '19:a@thread.other',
    ]) {
      expect(parseTeamsChannel(v).error).toBeTruthy();
    }
  });
});
