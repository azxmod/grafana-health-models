# Privacy

AzX Health Models is a Grafana plugin and an optional Microsoft Teams app. Whoever runs the Grafana decides what data
it reads and where its alerts go. The plugin sends nothing to its authors.

## What the plugin reads

- **Azure Monitor health models**: the models, entities, states and history, from the Azure Resource Manager API, with
  the identity that the Grafana's operator gives the plugin.
- **Custom health models**: the model files the operator provides, and the signals from the Grafana data sources those
  files name.
- **Grafana**: its teams, users and alert rules, through Grafana's own API, as the plugin's service account.

## What the plugin stores

The plugin keeps its data in its own database: SQLite next to Grafana, or a PostgreSQL or MySQL server that the operator
chooses. It holds the plugin's settings (models' owners, teams' channels, subscriptions, maintenance windows, mutes)
and its records of posted cards. A team's Teams Workflow link is stored encrypted.

## What the plugin sends, and where

Only when the operator sets it up:

- **Alert cards to Microsoft Teams**, through the AzX Health Models bot or a team's Workflow link. A card holds the
  model's and the entity's names, their health states, the signals, links back to the Grafana, and the Grafana login of
  whoever acknowledged, muted or closed it.
- **The images in the cards** (the health graph), drawn by the plugin and uploaded to the operator's
  own storage account. The card links to the image there.
- **Grafana's own alerting**: the plugin's alert rules use the contact points the operator configures in Grafana.

## The Teams app

The bot only sends. It has no messaging endpoint, so it doesn't read or receive messages, files or anything else from
Teams. It posts a card, updates it when the alert changes, and replies in the card's thread.

## Questions

Ask the operator of the Grafana you use, or open an issue in this repository.
