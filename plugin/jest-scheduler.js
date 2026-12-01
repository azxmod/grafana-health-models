// Runs after .config's jest-setup, before any test loads React. That setup gives jsdom Node's MessageChannel,
// whose open port keeps a worker alive after its tests (a single-worker run never exits; with several, Jest
// force-exits them). Without it React's scheduler falls back to setTimeout.
delete global.MessageChannel;
