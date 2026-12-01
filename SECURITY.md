# Security policy

This page says how to report a security vulnerability in AzX Health Models and which versions get fixes.

## Report a vulnerability

Report a vulnerability privately, never in a public issue, pull request or discussion.

1. Open the repository's **Security** tab.
2. Select **Report a vulnerability**.
3. Describe the problem: the affected version, the steps to reproduce it and the impact you see.

GitHub shows the report only to the maintainers. We confirm that we received it, work on a fix with you in a private
advisory, and credit you in the advisory unless you ask us not to.

## Supported versions

Fixes go into the latest release. Update to the latest release before you report a problem, if you can.

## What to include

- The plugin version, from the plugin's page in Grafana or the release you installed
- The Grafana version
- The source of the health models involved: custom health models, Azure Monitor health models or both
- Whether the problem needs a signed-in Grafana user, and which role

Leave out real credentials, tokens, tenant or subscription IDs and customer data. Use placeholders instead.
