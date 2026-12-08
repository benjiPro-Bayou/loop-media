import { describe, expect, it } from "vitest";
import { buildDraft } from "./connectorForm";

describe("buildDraft", () => {
  it("builds a body with typed settings and Vault references", () => {
    const r = buildDraft({
      baseUrl: "https://sandbox.bank-a.example/api",
      settings: [
        { key: "timeout_seconds", value: "20" },
        { key: "sandbox", value: "true" },
        { key: "region", value: "eu-1" },
        { key: "", value: "" },
      ],
      secretRefs: [{ key: "oauth_client", value: "vault:kv/connectors/bank-a#client_secret" }],
    });
    expect(r.errors).toEqual({});
    expect(r.body).toEqual({
      base_url: "https://sandbox.bank-a.example/api",
      settings: { timeout_seconds: 20, sandbox: true, region: "eu-1" },
      secret_refs: { oauth_client: "vault:kv/connectors/bank-a#client_secret" },
    });
  });

  it("refuses plain http, secret-looking settings and raw secrets", () => {
    const r = buildDraft({
      baseUrl: "http://bank.example",
      settings: [{ key: "api_key", value: "abc" }],
      secretRefs: [{ key: "client", value: "s3cr3t" }],
    });
    expect(r.body).toBeUndefined();
    expect(Object.keys(r.errors).sort()).toEqual(["base_url", "secret_refs.0", "settings.0"]);
  });
});
