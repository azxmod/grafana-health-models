import React from 'react';
import { RadioButtonGroup, Select } from '@grafana/ui';

import { ImagesChoice } from '../../settings';
import { Section } from '../Section';
import { smtpError } from './connections';
import { SecretSetting, TextSetting } from './fields';
import { IMAGES_OPTIONS } from './imagesOptions';
import { Check, Setting, WIDTH } from './Setting';
import { CheckState, TabProps } from './tabProps';

const SMTP_TLS = [
  { value: 'starttls', label: 'STARTTLS' },
  { value: 'tls', label: 'TLS' },
  { value: 'none', label: 'None' },
];

/** Whether the SMTP server answers, once the saved settings name one. */
function emailCheck({ status, saved }: TabProps): CheckState {
  if (!status?.email || !saved.smtp.host.trim()) {
    return undefined;
  }
  return status.email.ok
    ? { ok: true, text: 'Server answers' }
    : { ok: false, text: status.email.message ?? "Can't connect" };
}

/** The Email tab: the SMTP server the plugin sends its emails through (its answer checked in the title row), and the Emails' images. */
export function EmailTab(p: TabProps) {
  const { conn, onConn, general, onGeneral, managed, secretFields } = p;
  const storageSet = !!conn.imagesAccount.trim();
  const text = (
    key: 'host' | 'port' | 'from' | 'fromName' | 'user',
    label: string,
    env: string,
    description: string,
    extra: { placeholder?: string; width?: number; fallback?: string } = {}
  ) => (
    <TextSetting
      label={label}
      aria={`SMTP ${key === 'from' ? 'sender address' : key === 'fromName' ? 'sender name' : key === 'host' ? 'server' : key}`}
      env={env}
      managed={managed}
      description={description}
      value={conn.smtp[key]}
      onChange={(v) => onConn({ smtp: { ...conn.smtp, [key]: v } })}
      {...extra}
    />
  );
  return (
    <>
      <Section
        title="Email server"
        description="The SMTP server AzX Health Models sends its emails through, to the teams that have email addresses. Without a server no email is sent."
        actions={<Check state={emailCheck(p)} />}
      >
        {text('host', 'Server', 'GRAFANA_SMTP_HOST', 'The SMTP host.', { placeholder: 'smtp.example.com' })}
        {text('port', 'Port', 'GRAFANA_SMTP_PORT', 'Default: 587 (STARTTLS), 465 (TLS) or 25 (None).', {
          width: WIDTH.port,
          placeholder: '587',
          fallback: '587, 465 or 25 by TLS',
        })}
        <Setting
          label="TLS"
          env="GRAFANA_SMTP_TLS"
          managed={managed}
          value={conn.smtp.tls}
          fallback="STARTTLS"
          description="Default: STARTTLS."
        >
          <Select
            width={WIDTH.short}
            aria-label="SMTP TLS"
            options={SMTP_TLS}
            value={conn.smtp.tls || 'starttls'}
            onChange={(o) => onConn({ smtp: { ...conn.smtp, tls: o.value ?? '' } })}
          />
        </Setting>
        {text('from', 'Sender', 'GRAFANA_SMTP_FROM', 'The From address.', { placeholder: 'name@example.com' })}
        {text('fromName', 'Sender name', 'GRAFANA_SMTP_FROM_NAME', 'Default: AzX Health Models.', {
          fallback: 'AzX Health Models',
        })}
        {text('user', 'User', 'GRAFANA_SMTP_USER', 'Empty: no sign-in.')}
        <SecretSetting
          label="Password"
          aria="SMTP password"
          env="GRAFANA_SMTP_PASSWORD"
          managed={managed}
          description="It is never shown again once saved."
          secretKey="smtpPassword"
          draft={conn}
          fields={secretFields}
          onChange={onConn}
          error={smtpError(conn.smtp)}
        />
      </Section>
      <Section title="Emails">
        <Setting
          label="Images"
          env="GRAFANA_EMAIL_IMAGES"
          managed={managed}
          value={general.emailImages === 'linked' ? 'Linked' : ''}
          fallback="Embedded"
          description={
            storageSet
              ? 'Embedded attaches the image to each email (about 45 KB); Linked links it in the image storage, and Outlook blocks it until the reader allows. Default: Embedded.'
              : 'Embedded attaches the image to each email (about 45 KB); Linked needs the image storage (Images tab). Default: Embedded.'
          }
        >
          <RadioButtonGroup<ImagesChoice>
            aria-label="Email images"
            disabledOptions={storageSet ? [] : ['linked']}
            options={IMAGES_OPTIONS}
            value={general.emailImages}
            onChange={(emailImages) => onGeneral({ emailImages })}
          />
        </Setting>
      </Section>
    </>
  );
}
