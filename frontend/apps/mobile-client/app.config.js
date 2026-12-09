// Extends app.json. LOOP_TEST_BUILD=1 marks an internal test build: it may
// use plain HTTP (see plugins/with-test-build.js) and carries "test" in its
// name so it is not mistaken for a release. LOOP_PUBLIC_URL sets the default
// server; testers can still change it on the sign-in screen.
//
// LOOP_MOCK_DATA=1 builds the offline demo: every API call is answered from
// bundled sample data (src/lib/mock.ts) and sign-in skips Keycloak. It gets
// its own package id so it installs next to the server-backed test build.
module.exports = ({ config }) => {
  const mockData = process.env.LOOP_MOCK_DATA === "1";
  const test = process.env.LOOP_TEST_BUILD === "1" && !mockData;
  const origin = (process.env.LOOP_PUBLIC_URL || "").replace(/\/+$/, "");
  return {
    ...config,
    name: mockData ? `${config.name} (demo)` : test ? `${config.name} (test)` : config.name,
    android: { ...config.android, ...(mockData ? { package: `${config.android.package}.demo` } : {}) },
    plugins: [...(config.plugins || []), ...(test ? ["./plugins/with-test-build.js"] : [])],
    extra: {
      ...config.extra,
      // Test builds show sample content on screens whose API is not built yet.
      previewData: test || mockData,
      mockData,
      ...(origin ? { apiBaseUrl: `${origin}/v1`, oidcIssuer: `${origin}/auth/realms/loop` } : {}),
    },
  };
};
