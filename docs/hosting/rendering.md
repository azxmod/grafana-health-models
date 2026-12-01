# Graph images

Each alert card shows an image of the health model's graph, focused on the commitment. The AzX Health Models app plugin
draws it itself, inside the plugin. This page explains how an image is made, what it needs and how to switch it off.

## How an image is made

1. The plugin reads the model's graph through its datasource: every entity, its state and what its card shows, with the
   nested entities opened along the failing path.
2. It lays the graph out and draws it as a PNG, at most 2000 pixels wide and cut to the graph, in the same look as the graph panel on the dashboards. The PNG has a palette of 256 colors, taken from the image's own colors, so it is about 45 KB. A small **Powered by AzX** badge with the AzX logo sits in the top right corner, and a caption in the top left says the model's name and, with models in two or more tenants, its tenant ("online-shop · Production"), both in the dark and the light image. A renamed tenant draws the image again.
3. A Teams bot card embeds the image (no storage needed) and an email attaches it, unless the **Teams images** or **Email images** setting is **Linked**. Then, and for a Workflow link's card, the plugin uploads the image to the storage account and puts its link on the card or email.

A card has one image. For an alert on an entity that is not a commitment it is the entity's view: the entity in the middle, below it the failing path, above it its ancestors and the entities of other models that depend on it
([limits](../notifications/ms-teams.md#read-the-graph-image)). For a commitment it is the commitment's graph, with the nested entities opened along the failing path. The commitment's
card and everything it depends on or that depends on it are at full strength, the rest of the graph is dimmed.
Names in the image are drawn in Inter, which has Latin, Greek and Cyrillic letters; any other character shows as a
**?**. What the image shows, and how to read it: [Read the graph image](../notifications/ms-teams.md#read-the-graph-image).
Reading the graph takes as long as the datasource takes to answer.

## What drawing costs

An image is drawn inside Grafana, one at a time, in about 60 ms of CPU and about 30 MB of memory for a moment. There is
no container or browser to size. We measured it on a Grafana limited to 0.5 vCPU and 1 GiB (smaller than the Container Apps example's
default): 57 cards posted in three bursts of 19 within about two minutes. Grafana used 440 MiB idle and 554 MiB at its
peak, 65 % of one core at most, and no image failed. An image took 0.7 s at the median and 2.7 s at the 95th percentile,
with the CPU throttled and the cards waiting for each other.

## Why linked images need a storage account

Teams cards embed the image by default (no storage needed; [Teams cards](../notifications/ms-teams.md#choose-how-the-image-comes)). With the **Teams images** setting **Linked** the card shows a link instead: Teams keeps every message and what is embedded in it in the team's group mailbox, and a link keeps that small. Links need the account. The examples can create the account (`create_alert_images`: a private
container, blobs deleted after 365 days, its key in the Key Vault); [Container Apps](azure-container-apps.md) and
[App Service](azure-app-service.md) say how. With Embedded images no account is needed.

## Choose the image theme

The **Image theme** setting (**Images** tab, or `GRAFANA_RENDERING_IMAGE_THEME`, `image_theme` in the
examples) decides how many images a card needs.

| Theme | Images per graph | What Teams shows |
| --- | --- | --- |
| **Dark** (default) | 1 | The dark image to everyone. |
| **Light** | 1 | The light image to everyone. |
| **Both** | 2 | The image that matches each person's Teams theme. |

One theme halves the storage. The enriched alert's image is the one drawn theme (with **Both**, the light one). A
change of the setting draws the images of the next notification again; a card already posted keeps its images.

## Fewer images

A notification for an alert whose graph hasn't changed uses the images already on the card. The graph has changed when
an entity, an edge, a state, a nested entity or a state below the commitment is different, or when a card shows something
else: the alert counts, the failing signals, the objective figures, the maintenance mark or the left-out time. The alert's
own times don't count. A card whose image failed isn't reused: the next update draws again.

## When an image can't be made

The card is posted without the graph. It says "Graph not shown: …" with the reason: the graph couldn't be read, the
drawing failed, or the upload to the storage failed.

## Turn the images off

Switch **Draw images** off on the **Images** tab of the **Configuration** page, or set `GRAFANA_RENDERING_ENABLED` to `false` when
provisioned. The cards then have no graph. They still list the nested entities' states.

## For developers

The drawing is the packages `pkg/engine/healthmodels/graphlayout` (the layout, the same as the graph panel's) and `pkg/engine/notify/graphdraw`
(`go doc ./pkg/engine/notify/graphdraw` in `plugin/`). To draw the image of a model on your own Grafana, run
`go run ./tools/graphpng -h` in `plugin/`. Design notes: [Rendering](../design/rendering.md).
