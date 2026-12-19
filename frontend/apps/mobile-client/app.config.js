// Extends app.json. LOOP_TEST_BUILD=1 marks an internal test build: it may
// use plain HTTP (see plugins/with-test-build.js) and carries "test" in its
// name so it is not mistaken for a release. LOOP_PUBLIC_URL sets the default
// server; testers can still change it on the sign-in screen.
// LOOP_DEMO_BUILD=1 makes the demo build: it needs no server and runs on
// built-in sample data (src/lib/demo), for trying the app on a phone.
module.exports = ({ config }) => {
  const demo = process.env.LOOP_DEMO_BUILD === "1";
  const test = demo || process.env.LOOP_TEST_BUILD === "1";
  const origin = (process.env.LOOP_PUBLIC_URL || "").replace(/\/+$/, "");
  return {
    ...config,
    name: demo ? `${config.name} (demo)` : test ? `${config.name} (test)` : config.name,
    plugins: [...(config.plugins || []), ...(test ? ["./plugins/with-test-build.js"] : [])],
    extra: {
      ...config.extra,
      // Test builds show sample content on screens whose API is not built yet.
      previewData: test && !demo,
      demo,
      ...(origin ? { apiBaseUrl: `${origin}/v1`, oidcIssuer: `${origin}/auth/realms/loop` } : {}),
    },
  };
};
