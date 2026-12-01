import React from 'react';
import { RadioButtonGroup, Stack, Switch } from '@grafana/ui';

import { ImageTheme } from '../../settings';
import { Section } from '../Section';
import { nestingDepthError } from './connections';
import { SecretSetting, TextSetting } from './fields';
import { Check, Setting, WIDTH } from './Setting';
import { CheckState, TabProps } from './tabProps';

const IMAGE_THEMES: Array<{ value: ImageTheme; label: string }> = [
  { value: 'dark', label: 'Dark' },
  { value: 'light', label: 'Light' },
  { value: 'both', label: 'Both' },
];

/** The image storage account is set with its key: the plugin has what it needs to upload (there is no reachability check). */
function storageCheck({ saved, secretFields }: TabProps): CheckState {
  return saved.imagesAccount.trim() && secretFields?.imagesAccountKey ? { ok: true, text: 'Configured' } : undefined;
}

/** The Images tab: the graph images on the cards (Draw images in the title row, the theme, the nesting depth) and the image storage. */
export function ImagesTab(p: TabProps) {
  const { conn, onConn, general, onGeneral, managed, secretFields } = p;
  return (
    <>
      <Section
        title="Images on cards"
        description="The health graph AzX Health Models draws on each card. Off posts cards without it."
        actions={
          managed ? undefined : (
            <Stack gap={1} alignItems="center">
              <span>Draw images</span>
              <Switch
                aria-label="Draw images"
                value={general.rendering}
                onChange={(e) => onGeneral({ rendering: e.currentTarget.checked })}
              />
            </Stack>
          )
        }
      >
        {managed && (
          <Setting
            label="Draw images"
            env="GRAFANA_RENDERING_ENABLED"
            managed
            value={general.rendering ? 'On' : 'Off'}
            description="Default: on."
          >
            <span />
          </Setting>
        )}
        <Setting
          label="Theme"
          env="GRAFANA_RENDERING_IMAGE_THEME"
          managed={managed}
          value={general.imageTheme === 'dark' ? '' : general.imageTheme}
          fallback="Dark"
          description="Both draws every image twice, and Teams shows each person the one for their theme. Default: Dark."
        >
          <RadioButtonGroup
            aria-label="Image theme"
            options={IMAGE_THEMES}
            value={general.imageTheme}
            onChange={(imageTheme) => onGeneral({ imageTheme })}
          />
        </Setting>
        <TextSetting
          label="Nesting depth"
          aria="Nesting depth"
          env="GRAFANA_NESTING_DEPTH"
          managed={managed}
          description="Levels of nested entities opened along the failing path in a card image and the graph panel, 1 to 10. Default: 4."
          width={WIDTH.number}
          placeholder="4"
          fallback="4"
          value={conn.nestingDepth}
          onChange={(nestingDepth) => onConn({ nestingDepth })}
          error={nestingDepthError(conn.nestingDepth)}
        />
      </Section>
      <Section
        title="Image storage"
        description="The Azure Blob Storage account the images are uploaded to for Linked images and Workflow link cards."
        actions={<Check state={storageCheck(p)} />}
      >
        <TextSetting
          label="Account"
          aria="Image storage account"
          env="GF_EXTERNAL_IMAGE_STORAGE_AZURE_BLOB_ACCOUNT_NAME"
          managed={managed}
          description="The storage account's name."
          placeholder="storage account name"
          value={conn.imagesAccount}
          onChange={(imagesAccount) => onConn({ imagesAccount })}
        />
        <TextSetting
          label="Container"
          aria="Image storage container"
          env="GF_EXTERNAL_IMAGE_STORAGE_AZURE_BLOB_CONTAINER_NAME"
          managed={managed}
          description="The container the images go to."
          placeholder="container name"
          value={conn.imagesContainer}
          onChange={(imagesContainer) => onConn({ imagesContainer })}
        />
        <SecretSetting
          label="Account key"
          aria="Image storage account key"
          env="GF_EXTERNAL_IMAGE_STORAGE_AZURE_BLOB_ACCOUNT_KEY"
          managed={managed}
          description="It is never shown again once saved."
          secretKey="imagesAccountKey"
          draft={conn}
          fields={secretFields}
          onChange={onConn}
        />
      </Section>
    </>
  );
}
