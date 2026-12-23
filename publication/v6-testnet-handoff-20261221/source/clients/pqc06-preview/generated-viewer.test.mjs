// Exercise the exact inline script generated into preview.html. The document
// double is deliberate: no browser engine/server is required for this test.
import { readFileSync } from "node:fs";
import { createHash } from "node:crypto";
import { Script, createContext } from "node:vm";
import { test } from "node:test";
import assert from "node:assert/strict";
const html = readFileSync(new URL("./preview.html", import.meta.url), "utf8");
const script = html.match(/<script>([\s\S]*?)<\/script>/)[1];
const css = html.match(/<style>([\s\S]*?)<\/style>/)[1];
const hash = text => createHash("sha256").update(text).digest("base64");
test("built HTML exact content hashes match declared offline policy", () => {
  assert(html.includes("script-src 'sha256-"+hash(script)+"'"));
  assert(html.includes("style-src 'sha256-"+hash(css)+"'"));
  assert(html.includes("default-src 'none'"));
  assert(html.includes("connect-src 'none'"));
  assert(html.includes("form-action 'none'"));
});
function testDocument() {
  const ids = [...html.matchAll(/\bid="([^"]+)"/g)].map(m=>m[1]);
  assert.equal(new Set(ids).size, ids.length);
  const elements = Object.fromEntries(ids.map(id => {
    const handlers = new Map();
    return [id, {
      textContent: "", value: "", dataset: {},
      addEventListener(name, fn){ handlers.set(name,fn); },
      dispatch(name){let prevent=false;handlers.get(name)({preventDefault(){prevent=true;}});return prevent;},
    }];
  }));
  return {elements, getElementById(id){ return elements[id]; }};
}
test("exact built HTML program binds correctly and displays both SDK samples", () => {
  const doc = testDocument();
  new Script(script, {filename:"preview.html:inline"}).runInContext(createContext({document:doc}),{timeout:1000});
  const e=doc.elements;
  const visible = () => [e["preview-height"].textContent,e["preview-version"].textContent,e["preview-sequence"].textContent];
  assert.deepEqual(visible(),["—","—","—"]);
  assert.equal(e["preview-status"].dataset.state,"empty");
  e["sample-normal"].dispatch("click");
  assert.deepEqual(visible(),["23","1","1"]);
  assert.equal(e["preview-status"].dataset.state,"ready");
  e["sample-large"].dispatch("click");
  assert.deepEqual(visible(),["9,223,372,036,854,775,807","18,446,744,073,709,551,614","18,446,744,073,709,551,613"]);
  e["preview-json"].value="{";
  e["preview-json"].dispatch("input");
  assert.deepEqual(visible(),["—","—","—"]);
  assert.equal(e["preview-form"].dispatch("submit"),true);
  assert.equal(e["preview-status"].dataset.state,"unavailable");
  assert.deepEqual(visible(),["—","—","—"]);
  e["sample-normal"].dispatch("click");
  assert.deepEqual(visible(),["23","1","1"]);
  e["preview-clear"].dispatch("click");
  assert.equal(e["preview-json"].value,"");
  assert.deepEqual(visible(),["—","—","—"]);
});
