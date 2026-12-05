# Examples

Two Terraform roots that run Grafana with AzX Health Models in Azure. Copy one and change it.

| Example | What it runs |
| --- | --- |
| [`azure-container-apps`](azure-container-apps/README.md) | Grafana on Container Apps. |
| [`azure-app-service`](azure-app-service/README.md) | The same Grafana on one App Service plan. |

Both run the Grafana image of [`image/`](image/Dockerfile): stock Grafana with the plugin and its provisioning.
`deploy.sh` builds it and pushes it to your registry.
