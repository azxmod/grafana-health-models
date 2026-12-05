import { canReceive, channelText, teamDefaultModels, workflowProblem } from './teams';

describe('teams', () => {
  it("merges the default models of the user's teams: team order, each team's own order, each model once", () => {
    const teams = {
      '1': { defaultModels: ['custom/a', 'custom/b'] },
      '2': { defaultModels: ['CUSTOM/B', 'custom/c'] },
      '3': {},
    };
    expect(teamDefaultModels(teams, ['2', '1'])).toEqual(['CUSTOM/B', 'custom/c', 'custom/a']);
    expect(teamDefaultModels(teams, ['3'])).toEqual([]);
    expect(teamDefaultModels(undefined, ['1'])).toEqual([]);
  });

  it('says where the cards go, and whether the team can receive them', () => {
    expect(channelText({ channel: '19:x', workflowSet: true })).toBe('Its Workflow link');
    expect(channelText({ channel: '19:x' })).toBe('Teams channel');
    expect(channelText({})).toBe('No channel');
    expect(canReceive({ channel: '19:x' })).toBe(true);
    expect(canReceive({ workflowSet: true })).toBe(true);
    expect(canReceive({ contactPoint: 'Mail' })).toBe(true);
    expect(channelText({ contactPoint: 'Mail' })).toBe('Contact point');
    expect(channelText({ email: ['a@x.com'] })).toBe('Email');
    expect(canReceive({})).toBe(false);
    expect(canReceive(undefined)).toBe(false);
    // Only its members get the emails
    expect(canReceive({ emailViaMembers: true })).toBe(true);
    expect(channelText({ emailViaMembers: true })).toBe('Email');
    expect(canReceive({ emailMembers: true })).toBe(false);
  });
});

describe('a Workflow link that is not plain and sealed', () => {
  it('does not receive when it cannot be read, and says so', () => {
    const s = { workflowSet: true, workflowState: 'unreadable' as const };
    expect(canReceive(s)).toBe(false);
    expect(canReceive({ ...s, channel: '19:a@thread.tacv2' })).toBe(true);
    expect(channelText({ ...s, channel: '19:a@thread.tacv2' })).toBe('Teams channel');
    expect(workflowProblem(s)).toMatch(/can't be read: enter it again/);
  });

  it('works and is flagged when stored unencrypted', () => {
    const s = { workflowSet: true, workflowState: 'plain' as const };
    expect(canReceive(s)).toBe(true);
    expect(workflowProblem(s)).toMatch(/unencrypted/);
    expect(workflowProblem({ workflowSet: true })).toBeUndefined();
  });
});
