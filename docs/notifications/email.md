# Email

AzX Health Models sends its own email. A team that has email addresses gets every card as a thread of emails: the
state, what's wrong, the graph image and the same links as the Teams card. It works for Azure Monitor and custom
health models.

## What the email looks like

The email comes from **AzX Health Models**. The subject is `[Unhealthy] Checkout · online-shop`: the state, the
commitment and the model.

The body shows:

- the state, the severity and the heading ("Checkout is unhealthy");
- Azure's description of the problem, while the commitment fails;
- the commitment, the model, and since when it has the state; the model is a **Model** fact, always shown;
- the model's owner team and **Following · read-only** on a copy (the other emails have none), and a line when the commitment is muted or in maintenance;
- the graph image, attached to the email so it never expires, or linked if your Grafana admin chose that
  ([below](#choose-how-the-image-comes)); [how to read it](ms-teams.md#read-the-graph-image);
- the buttons, in rows: **Open model** (the model's page, on its Graph with the alert's entity picked), **Open entity**
  (the dashboard on that entity), **Timeline** and **Alert in Grafana**; then **Acknowledge**, **Mute** and **Resolve**;
  then a line of links to Azure, "In Azure: Health model · Alert". A row with nothing in it is left out.

The graph image is cut to the graph and drawn at twice the size, so the cards stay readable; select it to open the model's
page on the alert's entity (or the full-size image, when the images are linked).

The email has a dark version for mail apps that show one, and a plain-text part. Both end with a line that says what the
email is:

| Email | Last line |
| --- | --- |
| The first notice, or a change while the alert is open | Sent by AzX Health Models. Updates to this alert arrive as replies to this email. |
| The recovery, or an alert resolved manually | Sent by AzX Health Models. This alert is closed. A new alert arrives as a new email. |
| The test email | Sent by AzX Health Models. This is a test: no alert was raised. |

## Follow an incident in one thread

An email can't change after it is sent, so a card is a thread:

1. The first notice is a new email.
2. Every later change is a reply in the same thread: the state change ("Checkout  Degraded (Sev2) → Unhealthy (Sev1)"), the
   graph image when it was drawn again, and the entities that fail below the commitment ("Storage account  Unhealthy").
3. When the commitment recovers, a last reply says so. It is the alert email's card again, in green.
   - It has the Healthy chip, the severity and the incident number.
   - The title says "Checkout is healthy again after 11 min".
   - One line gives the cause that cleared ("Cause cleared: Storage account"). The alert's description is left out.
   - The facts are the same, and the Grafana buttons stay, without Acknowledge, Mute and Resolve.
4. An alert resolved manually is the same card ("Checkout resolved manually by <login>", with the reason).
   The next incident starts a new thread.

A change that doesn't change the state sends no email.

The **Resolve** button works for 30 days after the email. The plugin doesn't renew the link in an email, so use
**Resolve** on a card in a chat, or the model's page, for an incident that lasts longer.

## Give your team email addresses

1. Open **Settings** > **Teams** and select your team's row.
2. In the **Notifications** box, enter the addresses in **Email**, separated by commas.
3. Select **Save**, then **Send test email** to check that the mail arrives.

**Email the members** is the first row of the box, and it is on for every team. With it on, the team's cards are emailed
to each member's Grafana email address, whatever else the team has set up. Each way to reach a team works on its own:
the members, the listed addresses, the Teams channel, the Workflow link, the Slack channel and the contact point. Turn
the switch off for a team that keeps its own list.

How the members are emailed:

- The plugin reads the members when it sends an email, and again after a minute. Someone you add to the team today gets
  the next email.
- An address in both lists gets one email, whatever its case. A member without a valid email address is skipped.
- A Grafana user who is disabled but still a member of the team is emailed too: Grafana's members list doesn't say that
  a user is disabled. Remove such a user from the team.
- A team that lists no address, and whose members have none, has nobody to email. It sends nothing, shows no failure, and
  **Diagnostics** has a warning that names the team.
- If Grafana can't answer, the email goes to the listed addresses and the plugin logs a warning. With none listed, the
  email fails and the team's delivery badge says why.

**Send test email** also goes to the members when the switch is on.

### Who sees whom

The listed addresses are in the **To** line, so everyone who is listed sees them. The members are in **Bcc**: nobody sees
another member's address, and a member sees only the listed addresses. A team with no listed address sends to the
sender's own address, with the members in **Bcc**.

A message has at most 50 recipients, because mail relays often refuse more. A team with more members gets several
messages, the same email each time, with the same subject and thread headers, so every recipient's updates thread
together. If a relay refuses one message, the others are still sent, and the plugin logs the refused one.

The test email, like **Send test card** for Teams and Slack, looks like a real open alert: **TEST ·** in its heading, the
graph image and the **Open model** and **Open entity** buttons, and the test footer. It shows the team's default model,
else the first model the team owns, acts on or follows, on that model's first commitment (else its root). It has no
**Mute**, **Resolve**, **Acknowledge** or **Timeline** button, because no alert was raised, and it leaves no card or
incident behind. A team with no model gets the test without an image and a line that says why.

Team admins and Grafana Admins can change the addresses and the switch. A team can receive by email alone, without a
Teams channel.

Email follows the same rules as a Teams channel. The owner and the subscribed teams get it. A copy goes to the teams
that follow. **Post alert cards** off and **Mute** hold it back, and a maintenance window covers it.

A reply goes to the addresses and members the team has when it is sent, so an address you remove, or a member who leaves
the team, gets no more of a running thread.

## Choose how the image comes

The **Images** setting (**Configuration** > **Email** tab, [Settings](../settings.md#the-settings)) sets how
every email carries the graph image. Grafana Admins change it.

| Choice                 | What the email does                                                                                            |
| ---------------------- | -------------------------------------------------------------------------------------------------------------- |
| **Embedded** (default) | Attaches the image, about 45 KB in every email and reply. It needs no storage, and Outlook shows it at once. |
| **Linked**             | Links the image in the images storage, with the same signed link as the Teams card. Mailboxes stay small.    |

Outlook blocks linked images until the reader allows them. **Linked** is dimmed until the
[images storage](../hosting/rendering.md) is set up on **Configuration** > **Images**. If an image couldn't be
uploaded, the email attaches it anyway.

The line under **Email** shows whether the last email was sent, or why it wasn't. When emails keep failing, your
team's contact point gets the alert **Your health model alerts don't reach you by email**, with the reason and what to
do. See [Get an email when your cards don't reach Teams](ms-teams-reference.md#get-an-email-when-your-cards-dont-reach-teams).

## Set up the server

The plugin sends the email through an SMTP server you give it. Set it on **Configuration** > **Email**:

| Setting                     | What it is                                                                               |
| --------------------------- | ---------------------------------------------------------------------------------------- |
| **Server**, **Port**        | The SMTP server. The port defaults to 587 (STARTTLS), 465 (TLS) or 25 (None).            |
| **Sender**, **Sender name** | The From address, and its name (default **AzX Health Models**).                          |
| **User**, **Password**      | The sign-in, if the server needs one. The password is a secret and is never shown again. |
| **TLS**                     | **STARTTLS** (default), **TLS** or **None**.                                             |

A sign-in needs an encrypted connection (**STARTTLS** or **TLS**): the plugin sends the password only over TLS to a server
that isn't on the same machine. The row shows whether the server answers. A deployment that provisions the settings sets them in `GRAFANA_SMTP_HOST`,
`GRAFANA_SMTP_PORT`, `GRAFANA_SMTP_FROM`, `GRAFANA_SMTP_FROM_NAME`, `GRAFANA_SMTP_USER`, `GRAFANA_SMTP_PASSWORD` and
`GRAFANA_SMTP_TLS`. The local Grafana sends to Mailpit at http://localhost:8025.

## For developers

The channel is the package `pkg/engine/channels/email` (`go doc ./pkg/engine/channels/email` in `plugin/`), and the content is
`card.EmailMessage`. Design notes: [Chat platforms](../design/chat-platforms.md). For other tools, see
[Other channels](other-channels.md).
