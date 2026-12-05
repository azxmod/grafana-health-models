import React from 'react';
import { RadioButtonGroup } from '@grafana/ui';

import { ImagesChoice } from '../../settings';
import { Section } from '../Section';
import { SecretSetting } from './fields';
import { Check, Setting } from './Setting';
import { CheckState, TabProps } from './tabProps';
import { IMAGES_OPTIONS } from './imagesOptions';

/** Whether Slack accepts the saved bot token, once one is set. */
function slackCheck({ status, secretFields }: TabProps): CheckState {
  if (!status?.slack || !secretFields?.slackBotToken) {
    return undefined;
  }
  return status.slack.ok
    ? { ok: true, text: 'Signed in' }
    : { ok: false, text: `Can't sign in. ${status.slack.message ?? ''}`.trim() };
}

/**
 * The Slack tab: the Slack app's bot token (its sign-in checked in the title row) and the Slack cards' images choice.
 * The channels are the teams' own settings. The app is made from slack-app/manifest.yaml (slack-app/README.md).
 */
export function SlackTab(p: TabProps) {
  const { conn, onConn, general, onGeneral, managed, secretFields } = p;
  const storageSet = !!conn.imagesAccount.trim();
  return (
    <>
      <Section
        title="Slack app"
        description="Posts the cards to each team's Slack channel (set in the team's settings) and updates them in place. Without a token no card goes to Slack."
        actions={<Check state={slackCheck(p)} />}
      >
        <SecretSetting
          label="Bot token"
          aria="Slack bot token"
          env="GRAFANA_SLACK_BOT_TOKEN"
          managed={managed}
          description="The app's Bot User OAuth Token (xoxb-…), from Install App. It is never shown again once saved."
          secretKey="slackBotToken"
          draft={conn}
          fields={secretFields}
          onChange={onConn}
        />
      </Section>
      <Section title="Cards in Slack">
        <Setting
          label="Images"
          env="GRAFANA_SLACK_IMAGES"
          managed={managed}
          value={general.slackImages === 'linked' ? 'Linked' : ''}
          fallback="Embedded"
          description={
            storageSet
              ? 'Embedded uploads the image to Slack with the card (the app needs files:write); Linked links it in the image storage. Default: Embedded.'
              : 'Embedded uploads the image to Slack with the card (the app needs files:write); Linked needs the image storage (Images tab). Default: Embedded.'
          }
        >
          <RadioButtonGroup<ImagesChoice>
            aria-label="Slack images"
            disabledOptions={storageSet ? [] : ['linked']}
            options={IMAGES_OPTIONS}
            value={general.slackImages}
            onChange={(slackImages) => onGeneral({ slackImages })}
          />
        </Setting>
      </Section>
    </>
  );
}
