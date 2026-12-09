// Extends app.json. LOOP_TEST_BUILD=1 marks an internal test build: it may
// use plain HTTP (see plugins/with-test-build.js) and carries "test" in its
// name so it is not mistaken for a release. LOOP_PUBLIC_URL sets the default
// server; testers can still change it on the sign-in screen.
module.exports = ({ config }) => {
  const test = process.env.LOOP_TEST_BUILD === "1";
  const origin = (process.env.LOOP_PUBLIC_URL || "").replace(/\/+$/, "");
  return {
    ...config,
    name: test ? `${config.name} (test)` : config.name,
    plugins: [...(config.plugins || []), ...(test ? ["./plugins/with-test-build.js"] : [])],
    extra: {
      ...config.extra,
      // Test builds show sample content on screens whose API is not built yet.
      previewData: test,
      ...(origin ? { apiBaseUrl: `${origin}/v1`, oidcIssuer: `${origin}/auth/realms/loop` } : {}),
    },
  };
};
