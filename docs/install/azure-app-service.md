# Deploy to Azure App Service

This setup runs Grafana in one App Service web app. It costs about £53 a month.

To deploy it, follow [examples/azure-app-service](../../examples/azure-app-service/README.md). That page lists every
resource, the variables and the cost.

## What you get

| Part | Size | Notes |
| --- | --- | --- |
| App Service plan | B3: 4 vCPU, 7 GiB, one instance | Always On. |
| Grafana | the web app's main container | Reachable only from the IP ranges you allow. |
| Database | MySQL or PostgreSQL, smallest size | Reachable only from Azure services, over TLS. |
| Identity | User-assigned managed identity | Pulls the image, reads the health models and reads the secrets from the Key Vault. |
| Key Vault | Standard, RBAC | Holds every secret. Nothing secret is in `terraform.tfvars`. |

The web app sends its outbound traffic through a virtual network.

Its settings for secrets are Key Vault references, so the web app's configuration holds no secret value. Terraform
writes the generated secrets into the vault. You put the Teams bot's secret and the images storage key in yourself,
and rotate any secret there: see [Secrets](../../examples/azure-app-service/README.md#secrets).

## After the first deploy

The plugin's settings come from the environment, and its **Configuration** page shows them read-only.
Grafana draws the cards' images in its own process: [what drawing costs](../notifications/graph-images.md#what-drawing-costs). B3 is more than that needs; this example's size isn't measured on App Service, so a smaller plan is yours to try.

## Custom health models

The image has one sample custom model. To add yours, see [Deploy your models](../health-models/custom/deploy.md).
Keep one instance, so only one Grafana evaluates them.
