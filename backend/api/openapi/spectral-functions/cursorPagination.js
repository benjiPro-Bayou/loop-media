// A GET whose 200 body has next_cursor is a list: it must take the
// cursor and limit query parameters (brief rule 5). Runs on the resolved
// document, so $refs are already followed.
module.exports = (op) => {
  const schema = op?.responses?.["200"]?.content?.["application/json"]?.schema;
  if (!schema?.properties?.next_cursor) return [];
  const query = new Set((op.parameters ?? []).filter((p) => p.in === "query").map((p) => p.name));
  return ["cursor", "limit"]
    .filter((n) => !query.has(n))
    .map((n) => ({ message: `List operation is missing the ${n} query parameter.` }));
};
