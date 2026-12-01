import { slackChannelId } from './slackChannel';

describe('slackChannelId', () => {
  it('takes an ID as it is', () => {
    expect(slackChannelId(' C0123456789 ')).toBe('C0123456789');
  });
  it('reads the channel out of a link, with or without a message', () => {
    expect(slackChannelId('https://acme.slack.com/archives/C0123456789')).toBe('C0123456789');
    expect(slackChannelId('https://acme.slack.com/archives/G0123456789/p1700000000000000')).toBe('G0123456789');
  });
  it('leaves anything else for the backend to refuse', () => {
    expect(slackChannelId('https://example.com/archives/C0123456789')).toBe('https://example.com/archives/C0123456789');
  });
});
