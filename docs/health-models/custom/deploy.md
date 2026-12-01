# Deploy your custom models

Grafana reads custom health models from one folder on its own disk. This page shows how to point Grafana at the
folder and how to get your files into it.

## Set the folder

Set the same folder in two sections of Grafana's configuration. The datasource reads the models, and the AzX Health Models app plugin
evaluates them.

```ini
[plugin.azxmod-healthmodels-datasource]
custom_models_dir = /etc/grafana/custom-models

[plugin.azxmod-healthmodels-app]
custom_models_dir = /etc/grafana/custom-models
```

| If you leave out         | Then                                                                      |
| ------------------------ | ------------------------------------------------------------------------- |
| the datasource's setting | There are no custom models.                                               |
| the plugin's setting     | The models are listed, but nothing evaluates them, so reading them fails. |

Custom models need no Azure permissions. They work even without a working Azure sign-in. **Save & test** on the
datasource says how many custom models are loaded and how many files are invalid.

## What goes in the folder

- One model per file, named `*.yaml` or `*.yml`.
- Files in subfolders count too. Hidden files and folders are skipped.
- Two files with the same model name are an error for the second one, in path order.
- The datasources your signals query must exist in this Grafana. Provision them, or add them in Grafana.

## How changes load

Grafana reads the files when it starts. After that, it looks for changes at most every 10 seconds, whenever a
model is read. The alert rule reads them every check interval, so changes load even when nobody opens Grafana.

A file with a mistake isn't loaded. The other files still are. See
[Find mistakes in a file](write-a-model.md#find-mistakes-in-a-file).

## Choose where the files come from

| Where Grafana runs | How the files get there                                                                                                 |
| ------------------ | ----------------------------------------------------------------------------------------------------------------------- |
| The local Grafana  | The repository's `stack/models/custom/` folder is the models folder. Edit a file and it loads.                                |
| The Azure examples | The image has the folder with one sample model, `testdata-demo`. Add your files to the image, or mount your own folder. |
| Kubernetes         | Mount a ConfigMap at the folder. Updates load like edits.                                                               |

### Add your files to the image

The Azure examples build their image from `examples/image/Dockerfile`.

1. Put your files in the repository's `stack/models/custom/` folder.
2. Add a line to the Dockerfile for each file:

   ```dockerfile
   COPY stack/models/custom/my-shop.yaml /etc/grafana/custom-models/my-shop.yaml
   ```

3. Deploy the new image. See [Hosting](../../install/plan-a-deployment.md).

### Mount your own folder

Mount a folder at `/etc/grafana/custom-models`, for example an Azure Files share. The mount replaces the sample
model. Your models then change without a new image.

## Run one Grafana

The plugin evaluates the models. Run it on one Grafana instance only, as the Azure examples do. See
[Before you run custom models](overview.md#who-sees-what).

## Add a model in Grafana

Grafana Admins can add a model without a file on the Grafana host.

1. Open **Models** and select **Add model**.
2. Paste the model's YAML into the editor, or select **Upload file** and pick a `.yaml` file. The `name:` in the text is the model's name.
3. Select **Save**. If the text doesn't validate, the errors show under the editor with their line and path, and nothing is stored.

The model shows in the list within a few seconds. If a model of that name was saved before, you are asked first, and told who saved it and when. A name that a file in the models folder defines is refused.

To change the model, open its page, then **Settings**, then **Definition**. **Edit** opens the same editor, **Download YAML** saves the file and **Delete** removes the model. A model that comes from the folder shows the file that defines it and **Download YAML** only. The same models can be managed from a script or Terraform: [Custom models API](../../reference/custom-models-api.md).
