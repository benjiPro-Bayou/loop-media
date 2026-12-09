// Expo config plugin for test builds only (LOOP_TEST_BUILD=1). It lets the
// Android app talk to a development stack over plain HTTP on the local
// network, which Android blocks by default. Release builds for real users
// must not set LOOP_TEST_BUILD: they talk to an HTTPS server only.
const { withAndroidManifest } = require("expo/config-plugins");

module.exports = function withTestBuild(config) {
  return withAndroidManifest(config, (cfg) => {
    const app = cfg.modResults.manifest.application?.[0];
    if (app) app.$["android:usesCleartextTraffic"] = "true";
    return cfg;
  });
};
