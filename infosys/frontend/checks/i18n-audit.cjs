const { readdirSync, readFileSync } = require("node:fs");
const path = require("node:path");
const ts = require("typescript");

const root = path.resolve(__dirname, "..");
const visibleProps = new Set([
  "alt", "aria-label", "description", "empty", "label", "message", "placeholder",
  "subtitle", "title", "hint", "cta", "body",
]);

function readSource(file) {
  return ts.createSourceFile(file, readFileSync(file, "utf8"), ts.ScriptTarget.Latest, true);
}

function visit(node, callback) {
  callback(node);
  ts.forEachChild(node, (child) => visit(child, callback));
}

function sourceFiles(directory) {
  return readdirSync(directory, { withFileTypes: true }).flatMap((entry) => {
    const file = path.join(directory, entry.name);
    return entry.isDirectory() ? sourceFiles(file) : /\.tsx?$/.test(file) ? [file] : [];
  });
}

function dictionary() {
  const pathToDictionary = path.join(root, "lib/i18n.tsx");
  const source = readSource(pathToDictionary);
  const result = new Map();
  visit(source, (node) => {
    if (!ts.isVariableDeclaration(node) || node.name.getText(source) !== "DICT") return;
    for (const locale of node.initializer.properties) {
      const keys = new Map();
      for (const item of locale.initializer.properties) {
        const key = item.name.text;
        if (keys.has(key)) throw new Error(`Duplicate translation key ${locale.name.text}.${key}`);
        keys.set(key, item.initializer.text);
      }
      result.set(locale.name.text, keys);
    }
  });
  return result;
}

const messageCalls = /^(?:set(?:Error|FieldError|ReportError|DownloadError|NotifErr|NotifMsg|Saved|VoiceNote|Msg|Err)|toast\.(?:error|success|info)|(?:window\.)?(?:alert|confirm))$/

function checkSources() {
  const untranslated = [];
  const references = [];
  for (const file of ["app", "components", "lib"].flatMap((dir) => sourceFiles(path.join(root, dir)))) {
    const source = readSource(file);
    function record(node, value) {
      const text = value.trim().replace(/\s+/g, " ");
      if (!/[A-Za-z]{2}/.test(text)) return;
      const { line } = source.getLineAndCharacterOfPosition(node.getStart(source));
      untranslated.push({ file: path.relative(root, file), line: line + 1, text });
    }
    visit(source, (node) => {
      if (ts.isJsxText(node)) record(node, node.text);
      if (ts.isJsxAttribute(node) && visibleProps.has(node.name.getText(source)) &&
          node.initializer && ts.isStringLiteral(node.initializer)) {
        record(node, node.initializer.text);
      }
      if (ts.isPropertyAssignment(node) && visibleProps.has(node.name.getText(source)) &&
          ts.isStringLiteralLike(node.initializer)) {
        record(node, node.initializer.text);
      }
      if (ts.isCallExpression(node) && messageCalls.test(node.expression.getText(source))) {
        for (const argument of node.arguments) {
          if (ts.isStringLiteralLike(argument) && !/^[a-z]+(?:\.[a-zA-Z]+)+$/.test(argument.text)) {
            record(argument, argument.text);
          }
        }
      }
      if (ts.isStringLiteralLike(node) && (ts.isConditionalExpression(node.parent) ||
          ts.isJsxExpression(node.parent))) {
        if (/^[A-Z][a-z]+(?:[ ’&:/-]|$)/.test(node.text)) record(node, node.text);
      }
      if (ts.isCallExpression(node) && node.expression.getText(source) === "t" &&
          node.arguments[0] && ts.isStringLiteral(node.arguments[0]) && node.arguments[0].text.includes(".")) {
        references.push(node.arguments[0].text);
      }
    });
  }
  return { untranslated, references };
}

if (require.main === module) {
  for (const { file, line, text } of checkSources().untranslated) console.log(`${file}:${line}\t${text}`);
}
module.exports = { dictionary, checkSources };
