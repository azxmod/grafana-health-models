import CopyWebpackPlugin from 'copy-webpack-plugin';
import type { Configuration } from 'webpack';
import grafanaConfig, { Env } from './.config/webpack/webpack.config';

// The managed config (.config/) copies only the app's own logo and README; the nested plugins (src/datasource,
// src/panel) need theirs too: the logos at the paths their plugin.json names, the READMEs for their Overview tab.
const config = async (env: Env): Promise<Configuration> => {
  const baseConfig = await grafanaConfig(env);
  return {
    ...baseConfig,
    plugins: [
      ...(baseConfig.plugins ?? []),
      new CopyWebpackPlugin({
        patterns: [
          { from: '*/img/**', to: '.' },
          { from: '*/README.md', to: '.' },
          { from: '../NOTICE', to: '.' },
        ],
      }),
    ],
  };
};

export default config;
