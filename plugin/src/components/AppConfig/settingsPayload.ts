import { AppSettings, CUSTOM_INTERVAL_DEFAULT, ImagesChoice, ImageTheme, settingsOnly } from '../../settings';
import { ConnectionsDraft, connectionsJson, secretsToSend } from './connections';

/** The image and custom model settings as edited (saved by the Configuration page's Save). */
export interface GeneralDraft {
  /** Draw images: the cards get images (the Images tab). */
  rendering: boolean;
  /** The theme of the card images. */
  imageTheme: ImageTheme;
  /** How the Teams cards and the emails carry the image. */
  teamsImages: ImagesChoice;
  emailImages: ImagesChoice;
  slackImages: ImagesChoice;
  /** As typed: customIntervalError checks it. */
  customInterval: string;
}

/**
 * The app plugin's settings (jsonData) as the page saves them: what it doesn't edit kept, the operations left out (they
 * are in the state), rendering.enabled, rendering.imageTheme, teamsImages and emailImages from the page.
 */
export function settingsJson(jsonData: AppSettings | undefined, a: GeneralDraft, conn: ConnectionsDraft): AppSettings {
  return {
    ...settingsOnly(jsonData),
    rendering: { enabled: a.rendering, imageTheme: a.imageTheme },
    teamsImages: a.teamsImages === 'linked' ? 'linked' : undefined,
    emailImages: a.emailImages === 'linked' ? 'linked' : undefined,
    slackImages: a.slackImages === 'linked' ? 'linked' : undefined,
    ...connectionsJson(conn),
    customDefaultInterval: a.customInterval.trim() === CUSTOM_INTERVAL_DEFAULT ? undefined : a.customInterval.trim(),
  };
}

/** The value without its undefined fields, to compare settings as JSON saves them. */
function withoutUndefined(v: object): string {
  return JSON.stringify(JSON.parse(JSON.stringify(v)));
}

/**
 * What to send to the plugin's settings API: the settings when they changed and the secrets typed or cleared; nothing
 * (undefined) when neither did. A secret not sent stays as it is.
 */
export function settingsPayload(
  saved: AppSettings | undefined,
  settings: AppSettings,
  conn: ConnectionsDraft
): { jsonData: AppSettings; secureJsonData?: Record<string, string> } | undefined {
  const secrets = secretsToSend(conn);
  const secretsChanged = Object.keys(secrets).length > 0;
  if (!secretsChanged && withoutUndefined(settings) === withoutUndefined(saved ?? {})) {
    return undefined;
  }
  return { jsonData: settings, secureJsonData: secretsChanged ? secrets : undefined };
}
