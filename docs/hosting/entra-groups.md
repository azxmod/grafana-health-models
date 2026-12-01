# Sync team members from Entra ID groups

A Grafana team can take its members from an Entra ID group. The plugin reads the group from Microsoft Graph and makes the
team's members the group's users. People join or leave the group where you manage them, and the team follows within
five minutes.

Grafana teams are made and named in [Settings as code](../settings-file.md). The members come from the group, so you
don't add them in Grafana.

## How it works

1. A team names its group in the settings file or the [Settings API](../settings-api.md): `group: <object ID>`.
2. The plugin signs in to Microsoft Graph with the **Directory** setting (**Configuration** > **Directory**). It needs
   the application permissions `GroupMember.Read.All` (the groups' users) and `User.Read.All` (the lookup of team admins).
3. At start, within seconds of a change and every 5 minutes, the plugin reads the group's users, including those in
   nested groups. It matches each one to a Grafana user by email (case ignored), else by login: the user principal name.
4. It adds the matched users that aren't members and removes the members that aren't in the group. It never
   deletes the team.

**Team admins stay.** A team admin (the Grafana team permission Admin) who isn't in the group is kept while they still
exist in the directory tenant. The plugin looks them up by mail or user name, as it matches members. A team admin the
tenant no longer has is removed like a member. When the lookup fails, for example without `User.Read.All`, no team admin is
removed and **Diagnostics** names the missing permission.

A team admin who is a local Grafana account, such as `admin`, isn't in the tenant, so the sync removes them from the teams
it syncs. They stay Grafana Admins.

A group user who has no Grafana user yet is counted as **not signed in yet**. The plugin adds them in a later sync, once they
have signed in. Guests (`#EXT#` user names) match on their `mail`.

A team removed from the file, or a team whose `group:` line is removed, stays as it is and is no longer synced.

```yaml
teams:
  - name: Platform team
    group: 11111111-2222-3333-4444-555555555555
```

The group is the object ID on the group's page in Entra ID. A Grafana has one groups tenant: the one you set in
**Directory**.

## Choose how the plugin signs in

| Scenario | Where Grafana runs                                                | **Sign in with**                   | Token                                                                                        |
| -------- | ----------------------------------------------------------------- | ---------------------------------- | -------------------------------------------------------------------------------------------- |
| A        | In Azure, in the tenant that holds the groups                     | **Managed identity**               | The managed identity of Grafana                                                              |
| B        | In Azure, in another workforce tenant than the groups' tenant     | **Federated app**                  | A multitenant app registration that trusts the managed identity, asked in the groups' tenant |
| C        | Outside Azure, or the groups are in an Entra External ID tenant   | **Certificate** or **Client secret** | An app registration in the groups' tenant, with a certificate (preferred) or a client secret |

The settings are in the app's `directory` (`tenantId`, `clientId`, `identityClientId`, `auth`) and the secret
`directoryClientSecret` or `directoryClientCertificate`. On a provisioned Grafana they come from
`GRAFANA_DIRECTORY_TENANT_ID`, `GRAFANA_DIRECTORY_CLIENT_ID`, `GRAFANA_DIRECTORY_IDENTITY_CLIENT_ID`,
`GRAFANA_DIRECTORY_AUTH` (`managedIdentity`, `federated`, `secret` or `certificate`), `GRAFANA_DIRECTORY_CLIENT_SECRET`
and `GRAFANA_DIRECTORY_CLIENT_CERTIFICATE`. [Settings](../settings.md#the-plugins-settings).

The **Directory** box checks the sign-in and reads one page of groups. It shows **Signed in** or Graph's reason.

## Scenario A: Grafana's managed identity

1. In **Directory**, choose **Managed identity** and enter the **Tenant ID**. The managed identity reads the groups of
   its own tenant, whatever the Tenant ID says: the check on the **Directory** box reports a different tenant. For a user-assigned identity, enter its
   client ID as **Identity client ID**. Leave it empty for the system-assigned identity.
2. Grant the identity's service principal the Graph app roles `GroupMember.Read.All` and `User.Read.All`. Run this as an
   administrator of the tenant, with the identity's object ID in `PRINCIPAL_ID`:

   ```sh
   GRAPH_APP=00000003-0000-0000-c000-000000000000
   GRAPH_ID=$(az ad sp show --id $GRAPH_APP --query id -o tsv)
   for ROLE in GroupMember.Read.All User.Read.All; do
     ROLE_ID=$(az ad sp show --id $GRAPH_APP --query "appRoles[?value=='$ROLE'].id | [0]" -o tsv)
     az rest --method POST \
       --uri "https://graph.microsoft.com/v1.0/servicePrincipals/$PRINCIPAL_ID/appRoleAssignments" \
       --body "{\"principalId\":\"$PRINCIPAL_ID\",\"resourceId\":\"$GRAPH_ID\",\"appRoleId\":\"$ROLE_ID\"}"
   done
   ```

## Scenario B: Grafana in one tenant, the groups in another

The app registration lives in the tenant where Grafana runs (tenant A). Its federated credential trusts Grafana's
managed identity. The groups' tenant (tenant B) gives the app its permission.
[Configure an application to trust a managed identity](https://learn.microsoft.com/entra/workload-id/workload-identity-federation-config-app-trust-managed-identity).

1. In tenant A, create a multitenant app registration and note its client ID:

   ```sh
   az ad app create --display-name azx-health-models-groups --sign-in-audience AzureADMultipleOrgs \
     --query "{appId:appId,id:id}"
   ```

2. Add a federated credential that trusts the managed identity. The issuer is
   `https://login.microsoftonline.com/<tenant A>/v2.0` and the subject is the identity's object ID (`PRINCIPAL_ID`):

   ```sh
   az ad app federated-credential create --id <app object id> --parameters '{
     "name": "grafana-managed-identity",
     "issuer": "https://login.microsoftonline.com/<tenant A>/v2.0",
     "subject": "<PRINCIPAL_ID>",
     "audiences": ["api://AzureADTokenExchange"]
   }'
   ```

3. Add the application permissions `GroupMember.Read.All` and `User.Read.All` to the app:

   ```sh
   az ad app permission add --id <app client id> --api 00000003-0000-0000-c000-000000000000 \
     --api-permissions 98830695-27a2-44f7-8c18-0c3ebc9698f6=Role df021288-bdef-4463-88db-98f22de89214=Role
   ```

4. In tenant B, an administrator gives admin consent. This creates the app's service principal there and grants the
   permission:

   ```sh
   az login --tenant <tenant B>
   az ad sp create --id <app client id>
   az ad app permission admin-consent --id <app client id>
   ```

   If `admin-consent` can't find the app in tenant B, open
   `https://login.microsoftonline.com/<tenant B>/adminconsent?client_id=<app client id>` as an administrator.

5. In **Directory**, choose **Federated app**. Enter tenant B as **Tenant ID** and the app's client ID as
   **App client ID**. For a user-assigned identity, enter its client ID as **Identity client ID**.

One multitenant app serves several tenants, but a Grafana reads the groups of one tenant.

## Scenario C: an app registration with a secret or a certificate

1. In the groups' tenant, create the app registration, add the application permissions (`GroupMember.Read.All` and
   `User.Read.All`) and give admin consent:

   ```sh
   az ad app create --display-name azx-health-models-groups --query appId -o tsv
   az ad sp create --id <app client id>
   az ad app permission add --id <app client id> --api 00000003-0000-0000-c000-000000000000 \
     --api-permissions 98830695-27a2-44f7-8c18-0c3ebc9698f6=Role df021288-bdef-4463-88db-98f22de89214=Role
   az ad app permission admin-consent --id <app client id>
   ```

2. Make a credential and keep it out of files. A certificate is preferred: it can live in Key Vault and be rotated
   there. Either make one with the CLI, which writes a PEM with the certificate and its private key:

   ```sh
   az ad app credential reset --id <app client id> --create-cert --years 1 --query fileWithCertAndPrivateKey -o tsv
   ```

   or make a certificate in a Key Vault (policy `Self`, content type PEM) and download its PEM with the private key. The
   plugin reads a PEM with an unencrypted RSA private key. For a client secret instead:

   ```sh
   az ad app credential reset --id <app client id> --display-name grafana --years 1 --query password -o tsv
   ```

3. In **Directory**, choose **Certificate** (or **Client secret**). Enter the **Tenant ID** and the **App client ID**,
   and paste the PEM as **Certificate** (or the secret). On a provisioned Grafana set `GRAFANA_DIRECTORY_CLIENT_CERTIFICATE`
   (or `GRAFANA_DIRECTORY_CLIENT_SECRET`) in the environment; the Azure examples keep such a value in the Key Vault.

## People and groups in an Entra External ID tenant

An Entra External ID (external) tenant takes only single-tenant app registrations, so the multitenant app of scenario B
doesn't fit. A federated credential that trusts a managed identity needs the app and the identity in the same tenant, so
the managed identity of a Grafana in your workforce tenant can't be trusted either.

Use scenario C, whether Grafana runs in Azure or not:

1. Register the app in the external tenant (`az login --tenant <external tenant>`, `--allow-no-subscriptions` when it has
   none).
2. Grant `GroupMember.Read.All` and `User.Read.All` there and give admin consent, as in scenario C.
3. Give the app a certificate (preferred) or a client secret.
4. In **Directory**, choose **Certificate** or **Client secret** and enter the external tenant's ID.

## Service account permissions

The plugin changes team members as its service account. After an update that adds `teams.permissions:write` to the
plugin's `iam` in `plugin.json`, restart Grafana once: Grafana gives the service account its permissions at start.

## See who is in a team

**Settings** > **Teams** has a **Members** column with the number of people in each team. A team with **0** has nobody to
get its alert cards and emails.

The team's settings (the cog) have a **Members** box with each member's name and email. For a team that syncs from a
group it also says:

- **Synced from** the group, and how long ago the last sync ran. When the last sync failed, the box shows Graph's or
  Grafana's error.
- **Kept as admin** on a team admin who isn't in the group but stays because the tenant still has them.
- How many users in the group haven't signed in to Grafana yet.

The team's members and Grafana Admins see the list. Everyone else sees the count only. Grafana's team page lists the
same members. The box shows the last sync as the plugin stored it, so it is the same on every replica.

## See what happened

**Diagnostics** has a line for each synced team: how many members were added and removed, how many users are **not signed in
yet**, or the Graph error. A `403` says the app lacks `GroupMember.Read.All` or its admin consent. A team that names a group
while **Directory** isn't set up has a **Critical** line.

Each change is a line in Grafana's log, made by `settings file`. **Diagnostics** shows each team's last sync as the instance
that holds the plugin's state saw it.

For developers: `go doc ./pkg/features/groupsync` and `go doc ./pkg/engine/directory` in `plugin/`.
