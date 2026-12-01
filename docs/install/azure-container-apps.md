# Deploy to Azure Container Apps

This setup runs Grafana as one container app in a Container Apps environment. It's the setup we use for
development. It costs about £45 a month.

To deploy it, follow [examples/azure-container-apps](../../examples/azure-container-apps/README.md). That page lists
every resource, the variables and the cost.

## What you get

| Part | Size | Notes |
| --- | --- | --- |
| Grafana | 0.75 vCPU, 1.5 GiB, one replica (`replicas`), always on | Reachable only from the IP ranges you allow. |
| Database | MySQL or PostgreSQL, smallest size | Reachable only from Azure services, over TLS. |
| Identity | User-assigned managed identity | Pulls the image, reads the health models and reads the secrets from the Key Vault. |
| Key Vault | Standard, RBAC | Holds every secret. Nothing secret is in `terraform.tfvars`. |

The setup can also email you when Grafana stops reading alerts. Set `alert_emails` for that.

## Security

| Traffic | Protected by |
| --- | --- |
| Users to Grafana | HTTPS and the IP allow list |
| Grafana to storage, Teams and Azure | HTTPS |

Secrets are Key Vault references, so the container apps' configuration holds no secret value. Terraform writes the
generated secrets into the vault. You put the Teams bot's secret and the images storage key in yourself, and rotate any
secret there: see [Secrets](../../examples/azure-container-apps/README.md#secrets).

Don't run other apps in the same environment: they could reach Grafana past the IP allow
list.

## Custom health models

The image has one sample custom model. To add yours, see [Deploy your models](../health-models/custom/deploy.md).
Only the Grafana that holds the state's lock in the plugin's database evaluates them; every replica reads their states from the database ([replicas](replicas.md)).

## Run more than one replica

The example runs one replica. With `replicas = 2` and a Redis for Grafana's alerting (`create_alerting_redis = true`) it
runs two: the plugin's custom models and Azure models read the same on both, a stopped replica is taken over, and a card
is posted once. What each replica does, what a save does that reaches the replica without the state, and why Container
Apps needs Redis: [Run more than one replica](replicas.md).
