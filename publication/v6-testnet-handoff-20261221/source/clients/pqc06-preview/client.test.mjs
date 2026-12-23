import { readFileSync } from "node:fs";
import { test } from "node:test";
import assert from "node:assert/strict";
import { parsePreview, previewState, bindPreviewForm, SCHEMA, SCOPE, DISPOSITION } from "./client.mjs";

const source = JSON.parse(readFileSync(new URL("./testdata/actual-go-displays.json", import.meta.url), "utf8"));
const exact = {
  "TestPQC06DisplayDecimalPrecision/fixture": ["23", "1", "1"],
  "TestPQC06DisplayDecimalPrecision/javascript_limit": ["9,007,199,254,740,991", "9,007,199,254,740,991", "9,007,199,254,740,991"],
  "TestPQC06DisplayDecimalPrecision/above_javascript_limit": ["9,007,199,254,740,993", "9,007,199,254,740,995", "9,007,199,254,740,997"],
  "TestPQC06DisplayDecimalPrecision/largest_supported": ["9,223,372,036,854,775,807", "18,446,744,073,709,551,614", "18,446,744,073,709,551,613"],
  "TestPQC06DisplayFromSyntheticQuery/fixture": ["23", "1", "1"],
  "TestPQC06DisplayFromSyntheticQuery/large_counters": ["9,007,199,254,740,993", "9,007,199,254,740,995", "9,007,199,254,740,997"],
};
const normal = source["TestPQC06DisplayFromSyntheticQuery/fixture"];
const large = source["TestPQC06DisplayDecimalPrecision/largest_supported"];
const keys = ["height", "version", "registrationSequence"];
const encode = JSON.stringify;
assert.deepEqual(Object.keys(source).sort(), Object.keys(exact).sort());

for (const [name, record] of Object.entries(source)) {
  test("actual Go display " + name, () => {
    const before = encode(record);
    const dto = parsePreview(before);
    const state = previewState(before);
    assert.equal(dto.schema, SCHEMA);
    assert.equal(dto.scope, SCOPE);
    assert.equal(dto.disposition, DISPOSITION);
    assert.equal(state.kind, "ready");
    assert.deepEqual(keys.map(k => state.data[k]), exact[name]);
    for (let i=0;i<keys.length;i++) {
      assert.equal(typeof dto[keys[i]], "string");
      assert.equal(dto[keys[i]], exact[name][i].replaceAll(",", ""));
    }
    assert(Object.isFrozen(dto) && Object.isFrozen(state) && Object.isFrozen(state.data));
    assert.equal(encode(record), before);
  });
}

for (const [name, raw] of [
  ["empty", ""],
  ["invalid JSON", "{"],
  ["non-object", "[]"],
  ["unknown schema", encode({...normal, schema: "unsupported"})],
  ["unknown scope", encode({...normal, scope: "unsupported"})],
  ["unknown disposition", encode({...normal, disposition: "unavailable"})],
  ["missing field", encode(Object.fromEntries(Object.entries(normal).filter(([k]) => k !== "version")))],
  ["extra field", encode({...normal, note: "unexpected"})],
  ["unformatted numerical field", encode({...normal, height: 23})],
  ["zero sequence", encode({...normal, registrationSequence: "0"})],
  ["leading zero", encode({...normal, version: "01"})],
  ["height exceeds supported range", encode({...normal, height: "9223372036854775808"})],
  ["version exceeds supported range", encode({...normal, version: "18446744073709551615"})],
  ["sequence exceeds supported range", encode({...normal, registrationSequence: "18446744073709551615"})],
  ["oversized input", " ".repeat(4097)],
]) {
  test("client unavailable: " + name, () => {
    const state = previewState(raw);
    assert.equal(state.kind, name === "empty" ? "empty" : "unavailable");
    assert.equal(state.data, null);
    assert.equal(state.raw, undefined);
  });
}

function documentDouble() {
  const ids = ["preview-json","preview-status","preview-form","preview-clear","preview-height","preview-version","preview-sequence"];
  const elements = Object.fromEntries(ids.map(id => {
    const events = {};
    return [id, {
      textContent: "", value: "", dataset: {},
      addEventListener(type, fn) { events[type] = fn; },
      dispatch(type) { let prevented=false; events[type]({preventDefault(){prevented=true;}}); return prevented; },
    }];
  }));
  return { elements, getElementById(id){return elements[id];} };
}
test("view controller actual fixture -> edit -> large -> invalid -> recover -> clear", () => {
  const doc = documentDouble();
  const c = bindPreviewForm(doc);
  const el = doc.elements;
  const visible = () => ["preview-height","preview-version","preview-sequence"].map(k => el[k].textContent);
  const cleared = () => assert.deepEqual(visible(), ["—","—","—"]);
  assert.equal(el["preview-status"].dataset.state,"empty"); cleared();
  c.load(encode(normal));
  assert.equal(el["preview-status"].dataset.state,"ready");
  assert.deepEqual(visible(),["23","1","1"]);
  el["preview-json"].value = encode(large);
  el["preview-json"].dispatch("input");
  assert.equal(el["preview-status"].dataset.state,"empty"); cleared();
  assert.equal(el["preview-form"].dispatch("submit"),true);
  assert.deepEqual(visible(),exact["TestPQC06DisplayDecimalPrecision/largest_supported"]);
  c.load("{");
  assert.equal(el["preview-status"].dataset.state,"unavailable"); cleared();
  c.load(encode(normal));
  assert.deepEqual(visible(),["23","1","1"]);
  el["preview-clear"].dispatch("click");
  assert.equal(el["preview-json"].value,"");
  assert.equal(el["preview-status"].dataset.state,"empty"); cleared();
});

test("generated browser document embeds module and restricts outgoing connections", () => {
  const html = readFileSync(new URL("./preview.html",import.meta.url),"utf8");
  assert(html.includes("MAINNET NO-GO"));
  assert(html.includes("connect-src 'none'"));
  assert(html.includes("form-action 'none'"));
  assert(!/<(?:script|style|link|img)\b[^>]*\b(?:src|href)=/i.test(html));
  assert(html.includes('const controller = bindPreviewForm(document);'));
});
