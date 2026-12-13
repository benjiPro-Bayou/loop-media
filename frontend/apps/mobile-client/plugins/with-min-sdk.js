// Expo config plugin: Android 8.0 (API 26) is the oldest supported phone.
// VisionCamera compiles its HardwareBuffer support (the frames the Skia
// camera draws looks on, ADR 0039) only when minSdk is 26 or higher; with
// the default 24 every camera preview stays black. The CI emulator run
// found it ("HardwareBuffers require minSdk 26 or higher!").
const { withGradleProperties } = require("expo/config-plugins");

const MIN_SDK = "26";

module.exports = function withMinSdk(config) {
  return withGradleProperties(config, (cfg) => {
    const props = cfg.modResults.filter((p) => !(p.type === "property" && p.key === "android.minSdkVersion"));
    props.push({ type: "property", key: "android.minSdkVersion", value: MIN_SDK });
    cfg.modResults = props;
    return cfg;
  });
};
