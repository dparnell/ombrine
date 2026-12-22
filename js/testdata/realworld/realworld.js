globalThis.window = globalThis;
function load(path, extra) {
  var src = readFile(path);
  var module = { exports: {} };
  var f = new Function("module", "exports", "require", src + "\n;" + (extra || ""));
  f(module, module.exports, function (n) { throw new Error("no require: " + n); });
  return module.exports;
}
var t0 = now();
var acorn = load("/usr/share/nodejs/acorn/dist/acorn.js");
var self = readFile("/usr/share/nodejs/acorn/dist/acorn.js");
var ast = acorn.parse(self, { ecmaVersion: 2022 });
var count = 0; (function walk(n) { if (n && typeof n === "object") { if (n.type) count++; for (var k in n) walk(n[k]); } })(ast);
print("acorn self-parse nodes", count, JSON.stringify(ast).length);
var t1 = now();
var _ = load("/usr/share/nodejs/lodash/lodash.js");
print("lodash", _.VERSION, JSON.stringify(_.chunk([1, 2, 3, 4, 5], 2)), _.camelCase("Foo Bar-baz"), JSON.stringify(_.groupBy([6.1, 4.2, 6.3], Math.floor)), _.template("hi <%= name %>!")({ name: "x" }), JSON.stringify(_.sortBy([{ a: 3 }, { a: 1 }], "a")), _.debounce ? "debounce" : "");
print(JSON.stringify(_.merge({ a: [{ b: 2 }] }, { a: [{ c: 3 }] })), _.isEqual({ a: [1, { b: new Date(0) }] }, { a: [1, { b: new Date(0) }] }), JSON.stringify(_.uniqBy([2.1, 1.2, 2.3], Math.floor)), _.kebabCase("helloWorldFoo"), _.escape("<a href='x'>"));
var t2 = now();
var yaml = load("/usr/share/nodejs/js-yaml/dist/js-yaml.js");
var doc = yaml.load("a: 1\nb: [x, y, {z: true}]\nc:\n  d: 2020-01-02\n  e: |\n    multi\n    line\n");
print("yaml", JSON.stringify(doc), yaml.dump({ k: [1, "two", { three: null }] }).replace(/\n/g, "\\n"));
var esprima = load("/usr/share/javascript/esprima/esprima.js");
var tokens = esprima.tokenize("const answer = 42 /* c */ + `t${x}`;");
print("esprima", tokens.length, JSON.stringify(esprima.parseScript("var f = (a, {b}) => a || b").body[0].declarations[0].init.params.map(p => p.type)));
var ep = esprima.parseScript(readFile("/usr/share/javascript/esprima/esprima.js"));
print("esprima self-parse", ep.body.length, JSON.stringify(ep).length);
