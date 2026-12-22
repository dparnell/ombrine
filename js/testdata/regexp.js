var re = /(\w+)\s(\w+)/; print("John Smith".replace(re, "$2, $1"), re.source, re.flags, re.global, String(re), re.lastIndex);
var g = /o/g; print(g.test("foo"), g.lastIndex, g.test("foo"), g.lastIndex, g.test("foo"), g.lastIndex);
var y = /a/y; print(y.test("ba"), y.lastIndex, (y.lastIndex = 1, y.test("ba")), y.lastIndex);
print(/^[\w.]+@\w+\.\w{2,}$/.test("a.b@ex.com"), /\bfoo\b/.test("a foo b"), /(?:x|y)+/.exec("xyxyz")[0], /a{2,3}/.exec("aaaa")[0], /a+?/.exec("aaa")[0]);
print(/(?<=\$)\d+/.exec("cost $42")[0], /(?<!\$)\b\d+/.exec("$42 17")[0], /\d+(?=%)/.exec("50% off")[0], /\d+(?!%)/.exec("50% 30")[0]);
print(/(\d)\1/.test("11"), /(?<n>a)\k<n>/.test("aa"), /^.$/u.test("😀"), /^.$/.test("😀"), /\u{1F600}/u.test("😀"), /[😀]/u.test("😀"));
print(/./s.test("\n"), /./.test("\n"), /^b/m.test("a\nb"), /A/i.test("a"), /\p{L}+/u.exec("héllo1")[0], /\p{Script=Greek}/u.test("α"));
var m = /(?<year>\d{4})-(?<month>\d{2})/d.exec("on 2024-05"); print(m.groups.year, m.groups.month, m.index, m.indices[1].join(), m.indices.groups.month.join(), m.input);
print("aBc".replace(/b/i, x => x + x), "a.b.c".split("."), "a1b2".split(/\d/), "a1b2".split(/(\d)/), "test".split(/(?:)/u).length, "".split(/x/).length);
print("x".replace(/x/, "$'"), "abc".replace(/b/, "[$`|$'|$&]"), "aaa".replace(/a/g, "$0"), "abc".replace(/(b)/, "$1$2$11"), "abc".replace(/(?<L>b)/, "<$<L>>"));
print(JSON.stringify("ab12cd34".match(/\d+/g)), JSON.stringify("abc".match(/z/g)), JSON.stringify("abc".match(/(b)(c)/).slice()), "abc".search(/z/));
print([..."a1b2c3".matchAll(/[a-z](\d)/g)].map(m => m[1]).join(), "aaa".replaceAll(/a/g, "b")); try { "a".matchAll(/a/); } catch (e) { print(e.name); }
print(new RegExp("a|b", "g").flags, new RegExp(/x/gi).flags, new RegExp(/x/g, "y").flags, String(new RegExp("/")), String(new RegExp("")), String(new RegExp("\n")));
try { new RegExp("["); } catch (e) { print(e.name); } try { new RegExp("a", "gg"); } catch (e) { print(e.name); } try { eval("/(?<a>x)(?<a>y)/"); } catch (e) { print(e.name); }
print(/[^]/.test("\n"), /[\b]/.test("\b"), /\cJ/.test("\n"), /\0/.test("\0"), /[\d-z]/.test("-"), /\x41\u0042/.test("AB"), /a|/.exec("b")[0] === "");
print(/(a)|(b)/.exec("b").length, /(a)|(b)/.exec("b")[1], /(?:a*)*b/.test("aaab"), /(a*)*b/.exec("b")[1], /(z)((a+)?(b+)?(c))*/.exec("zaacbbbcac").join());
print(RegExp.prototype.toString.call(/a/g), Object.prototype.toString.call(/x/), /x/ instanceof RegExp, typeof /x/, /a/.constructor === RegExp);
var lastIdx = /a/g; lastIdx.lastIndex = 5; print("aaa".replace(lastIdx, "b"), lastIdx.lastIndex);
var custom = { [Symbol.replace](s, r) { return "custom:" + s + r; } }; print("str".replace(custom, "!"));
print(/[a-z]/gi[Symbol.split]("aXbYc").join(), RegExp.prototype[Symbol.match].call(/b/, "abc")[0]);
print(/\s+/.test("\u00a0\ufeff\u2028"), "  a  b ".split(/\s+/).join("|"), /[\s\S]+/.exec("x\ny")[0].length);
print("abc".replace(/(?:)/g, "-"), "😀😀".replace(/(?:)/gu, "-"), "😀".replace(/(?:)/g, "-").length);
print(/^(?:(?:25[0-5]|2[0-4]\d|1?\d?\d)\.){3}(?:25[0-5]|2[0-4]\d|1?\d?\d)$/.test("192.168.1.255"), /^(\w+)@(\w+)\.com$/.exec("me@x.com").slice(1).join());
print(RegExp.escape ? RegExp.escape("a.b") : "\\x61\\.b", /[\p{Lu}]/u.test("A"), /\P{Lu}/u.test("A"), /[^\p{Lu}]/u.test("a"));
print(/ab/v ? "v-flag" : "", /[\p{L}--[a-z]]/v.test("a"), /[\p{L}--[a-z]]/v.test("A"), /[[a-z]&&[aeiou]]/v.test("e"));
