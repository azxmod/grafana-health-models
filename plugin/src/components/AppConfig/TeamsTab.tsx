import React from 'react';
import { RadioButtonGroup } from '@grafana/ui';

import { ImagesChoice } from '../../settings';
import { Section } from '../Section';
import { botIncomplete, generateStateKey } from './connections';
import { SecretSetting, TextSetting } from './fields';
import { Check, Setting } from './Setting';
import { CheckState, TabProps } from './tabProps';
import { IMAGES_OPTIONS } from './imagesOptions';

/** The Teams bot's sign-in, once the saved settings name a bot; none without one (the backend has nothing to check). */
export function botCheck({ status, saved, secretFields }: TabProps): CheckState {
  if (!status?.bot || !saved.teamsBotAppId.trim() || !secretFields?.teamsBotAppSecret) {
    return undefined;
  }
  return status.bot.ok
    ? { ok: true, text: 'Signed in' }
    : { ok: false, text: `Can't sign in. ${status.bot.message ?? ''}`.trim() };
}

/**
 * The Teams tab: the Teams bot (its sign-in checked in the title row) and what the cards in Teams need: the Teams
 * images choice and the state encryption key that seals the Workflow links.
 */
export function TeamsTab(p: TabProps) {
  const { conn, onConn, general, onGeneral, managed, secretFields } = p;
  const storageSet = !!conn.imagesAccount.trim();
  const text = (
    key: 'teamsBotAppId' | 'teamsBotTenantId' | 'teamsTenantId',
    label: string,
    aria: string,
    env: string,
    description: string
  ) => (
    <TextSetting
      label={label}
      aria={aria}
      env={env}
      managed={managed}
      description={description}
      placeholder="xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx"
      value={conn[key]}
      onChange={(v) => onConn({ [key]: v })}
    />
  );
  return (
    <>
      <Section
        title="Teams bot"
        description="Posts the cards to each team's Teams channel (set in the team's settings) and updates them in place."
        actions={<Check state={botCheck(p)} />}
      >
        {text('teamsBotAppId', 'App ID', 'Teams bot app ID', 'GRAFANA_TEAMS_BOT_APP_ID', "The bot's Entra app.")}
        {text(
          'teamsBotTenantId',
          'Tenant ID',
          'Teams bot tenant ID',
          'GRAFANA_TEAMS_BOT_TENANT_ID',
          "The bot's Entra tenant."
        )}
        {text(
          'teamsTenantId',
          'Teams tenant ID',
          'Teams tenant ID',
          'GRAFANA_TEAMS_TENANT_ID',
          "Only when the channels are in another tenant than the bot's. Default: the bot's tenant."
        )}
        <SecretSetting
          label="Secret"
          aria="Teams bot secret"
          env="GRAFANA_TEAMS_BOT_APP_SECRET"
          managed={managed}
          description="The bot's client secret. It is never shown again once saved."
          secretKey="teamsBotAppSecret"
          draft={conn}
          fields={secretFields}
          onChange={onConn}
          error={botIncomplete(conn, secretFields)}
        />
      </Section>
      <Section title="Cards in Teams">
        <Setting
          label="Images"
          env="GRAFANA_TEAMS_IMAGES"
          managed={managed}
          value={general.teamsImages === 'linked' ? 'Linked' : ''}
          fallback="Embedded"
          description={
            storageSet
              ? 'Embedded puts the image in the card; Linked links the full-size image in the image storage, so the Teams messages stay small. Default: Embedded.'
              : 'Embedded puts the image in the card; Linked needs the image storage (Images tab). Default: Embedded.'
          }
        >
          <RadioButtonGroup<ImagesChoice>
            aria-label="Teams images"
            disabledOptions={storageSet ? [] : ['linked']}
            options={IMAGES_OPTIONS}
            value={general.teamsImages}
            onChange={(teamsImages) => onGeneral({ teamsImages })}
          />
        </Setting>
        <SecretSetting
          label="State encryption key"
          aria="State encryption key"
          env="GRAFANA_STATE_ENCRYPTION_KEY"
          managed={managed}
          description="Seals the teams' Workflow links in the state: 32 random bytes, base64. Keep a copy: without it the links are entered again. Default: none, and no link can be saved."
          secretKey="stateEncryptionKey"
          draft={conn}
          fields={secretFields}
          onChange={onConn}
          generate={generateStateKey}
          confirmReset={{
            title: 'Reset the state encryption key',
            body: "Saved Workflow links can't be read with a new key; teams enter them again.",
            confirmText: 'Reset the key',
          }}
          error={p.status?.stateKey?.message}
        />
      </Section>
    </>
  );
}
