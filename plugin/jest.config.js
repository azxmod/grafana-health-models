// force timezone to UTC to allow tests to work regardless of local timezone
// generally used by snapshots, but can affect specific tests
process.env.TZ = 'UTC';

// Jest configuration provided by Grafana scaffolding
const base = require('./.config/jest.config');

module.exports = {
  ...base,
  // React's scheduler without MessageChannel, so test workers exit (jest-scheduler.js)
  setupFilesAfterEnv: [...base.setupFilesAfterEnv, '<rootDir>/jest-scheduler.js'],
};
