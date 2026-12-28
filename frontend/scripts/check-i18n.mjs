/* global console, process */
import fs from "node:fs";
import path from "node:path";
import ts from "typescript";

const frontendRoot = path.resolve(import.meta.dirname, "..");
const srcRoot = path.join(frontendRoot, "src");
const enDir = path.join(srcRoot, "i18n", "messages", "en");
const ZH_RE = /[\u4e00-\u9fff]/;

function listFiles(dir, pred) {
  const out = [];
  for (const entry of fs.readdirSync(dir, { withFileTypes: true })) {
    const full = path.join(dir, entry.name);
    if (entry.isDirectory()) out.push(...listFiles(full, pred));
    else if (pred(full, entry.name)) out.push(full);
  }
  return out;
}

function parse(file) {
  const text = fs.readFileSync(file, "utf8");
  return ts.createSourceFile(file, text, ts.ScriptTarget.Latest, true, file.endsWith(".tsx") ? ts.ScriptKind.TSX : ts.ScriptKind.TS);
}

function stringValue(node) {
  if (ts.isStringLiteral(node) || ts.isNoSubstitutionTemplateLiteral(node)) return node.text;
  return null;
}

function isPropertyName(node) {
  const p = node.parent;
  if (!p) return false;
  if (ts.isPropertyAssignment(p) && p.name === node) return true;
  if (ts.isPropertySignature(p) && p.name === node) return true;
  if (ts.isMethodDeclaration(p) && p.name === node) return true;
  if (ts.isPropertyDeclaration(p) && p.name === node) return true;
  return false;
}

function isInsideTKey(node) {
  let cur = node;
  let parent = cur.parent;
  while (parent) {
    if (ts.isCallExpression(parent) && ts.isIdentifier(parent.expression) && parent.expression.text === "t" && parent.arguments[0] === cur) return true;
    if (ts.isCallExpression(parent) && ts.isIdentifier(parent.expression) && parent.expression.text === "t") return true;
    cur = parent;
    parent = cur.parent;
  }
  return false;
}

// 1. 读取英文词典（支持 .ts 对象字面量，每个 key 必须是字符串字面量）。
const en = new Map();
const conflicts = [];
for (const file of listFiles(enDir, (f) => f.endsWith(".ts") && path.basename(f) !== "index.ts")) {
  const sf = parse(file);
  function visit(node) {
    if (ts.isPropertyAssignment(node)) {
      const key = stringValue(node.name);
      const val = stringValue(node.initializer);
      if (key !== null && val !== null) {
        if (en.has(key) && en.get(key) !== val) {
          conflicts.push(`${path.relative(srcRoot, file)}: duplicate key ${JSON.stringify(key)}: ${JSON.stringify(en.get(key))} vs ${JSON.stringify(val)}`);
        }
        en.set(key, val);
      }
    }
    ts.forEachChild(node, visit);
  }
  visit(sf);
}

// 2. 扫描业务源码：检查 t() key 是否齐全，以及是否还有未包装的用户可见中文。
const missingKeys = [];
const untranslated = [];
const usedKeys = new Set();
const files = listFiles(srcRoot, (f) => (f.endsWith(".ts") || f.endsWith(".tsx")) && !f.includes(".test.") && !f.includes(`${path.sep}i18n${path.sep}messages${path.sep}`));

for (const file of files) {
  const rel = path.relative(srcRoot, file);
  if (rel === path.join("i18n", "index.ts")) continue;
  const sf = parse(file);
  function loc(node) {
    const { line, character } = sf.getLineAndCharacterOfPosition(node.getStart(sf));
    return `${rel}:${line + 1}:${character + 1}`;
  }
  function visit(node) {
    if (ts.isCallExpression(node) && ts.isIdentifier(node.expression) && node.expression.text === "t") {
      const key = node.arguments.length ? stringValue(node.arguments[0]) : null;
      if (key !== null) {
        usedKeys.add(key);
        if (!en.has(key)) missingKeys.push(`${loc(node)} missing EN key: ${JSON.stringify(key)}`);
      }
    }
    if (ts.isJsxText(node) && ZH_RE.test(node.text)) {
      untranslated.push(`${loc(node)} JSX text: ${JSON.stringify(node.text.trim().slice(0, 80))}`);
    }
    if (ts.isTemplateExpression(node)) {
      const raw = node.getText(sf);
      if (ZH_RE.test(raw)) untranslated.push(`${loc(node)} template literal: ${JSON.stringify(raw.replace(/\s+/g, " ").slice(0, 100))}`);
    }
    const sv = stringValue(node);
    if (sv !== null && ZH_RE.test(sv)) {
      let skip = false;
      const p = node.parent;
      if (!p) skip = true;
      else if (isPropertyName(node)) skip = true;
      else if (isInsideTKey(node)) skip = true;
      else if (ts.isImportDeclaration(p) || ts.isExportDeclaration(p)) skip = true;
      else if (ts.isLiteralTypeNode(p) || ts.isTypeAliasDeclaration(p)) skip = true;
      else if (ts.isImportSpecifier(p) || ts.isExportSpecifier(p)) skip = true;
      if (!skip) untranslated.push(`${loc(node)} string: ${JSON.stringify(sv.slice(0, 100))}`);
    }
    ts.forEachChild(node, visit);
  }
  visit(sf);
}

let failed = false;
if (missingKeys.length) {
  failed = true;
  console.error("Missing English translation keys:");
  for (const line of missingKeys) console.error("  " + line);
}
if (untranslated.length) {
  failed = true;
  console.error("Untranslated Chinese strings:");
  for (const line of untranslated) console.error("  " + line);
}
if (conflicts.length) {
  failed = true;
  console.error("Conflicting duplicate English keys:");
  for (const line of conflicts) console.error("  " + line);
}
if (failed) {
  console.error(`i18n check failed: ${missingKeys.length} missing key(s), ${untranslated.length} untranslated string(s), ${conflicts.length} conflict(s).`);
  process.exit(1);
}
console.log(`i18n check passed: ${files.length} source files scanned, ${usedKeys.size} t() keys, ${en.size} English entries.`);
