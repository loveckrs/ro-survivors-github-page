const vm = require("node:vm");
const fs = require("node:fs");
const [htmlPath, bundlePath, workerPath] = process.argv.slice(2);
if (!workerPath) throw Error("usage: node patch-home-locale.cjs <index.html> <soul_linker JS> <sw.js>");
let html = fs.readFileSync(htmlPath, "utf8");
let soul = fs.readFileSync(bundlePath, "utf8");
let sw = fs.readFileSync(workerPath, "utf8");
function replace(value, original, next) {
  if (value.split(original).length !== 2) throw Error("Unexpected match count: " + original.slice(0, 160));
  return value.replace(original, () => next);
}
const languages = ["es", "en", "zh-TW", "pt-BR", "ja"];
const keys = ["cl", "oN", "tN", "aN"];
function dictionary(key) {
  const start = soul.indexOf(key + "={");
  if (start < 0) throw Error("Missing dictionary " + key);
  let i = start + key.length + 1, depth = 0, quote = "";
  for (; i < soul.length; i++) {
    const c = soul[i];
    if (quote) {
      if (c === "\\") i++;
      else if (c === quote) quote = "";
    } else if (c === '"' || c === "'" || c === "`") quote = c;
    else if (c === "{") depth++;
    else if (c === "}" && --depth === 0) return vm.runInNewContext("(" + soul.slice(start + key.length + 1, i + 1) + ")");
  }
  throw Error("Missing end of " + key);
}
const [en, zh, pt, ja] = keys.map(dictionary);
const catalogs = [null, en, zh, pt, ja];
const before = html.indexOf('<div id="splash">');
const after = html.indexOf('<!--/email_off-->', before);
if (before < 0 || after < 0) throw Error("Missing home markup");
const home = html.slice(before, after).replace(/<!--[\s\S]*?-->/g, "");
const decode = s => s.replace(/&(?:amp|quot|apos|lt|gt|#39);/g, v => ({
  "&amp;":"&", "&quot;":'"', "&apos;":"'", "&#39;":"'", "&lt;":"<", "&gt;":">"
})[v]);
const wanted = new Set([
  ...Array.from(home.matchAll(/>([^<>]+)</g), m => decode(m[1].trim())),
  ...Array.from(home.matchAll(/\b(?:title|aria-label|placeholder)="([^"]*)"/g), m => decode(m[1])),
  "Actualizando… {p}%"
]);
const table = Object.create(null);
for (const label of wanted) {
  if (!label) continue;
  const row = catalogs.map(cat => cat && Object.hasOwn(cat, label) ? cat[label] : label);
  if (row.some(v => v !== label)) table[label] = row;
}
for (const label of ["Geffen te espera", "Invitado", "Entrar", "Crear cuenta", "Cargando…", "Novedades"]) {
  if (!table[label]?.[2] || table[label][2] === label) throw Error("Missing home translation: " + label);
}
const choose = 'function roInitialLocale(settings){return '+ JSON.stringify(languages) +'.includes(settings?.lang)?settings.lang:"zh-TW"}';
const boot = `<script id="ro-home-locale">
(() => {
  ${choose}
  let saved;
  try { saved = JSON.parse(localStorage.getItem("ro-survivors:settings")); } catch {}
  const lang = roInitialLocale(saved);
  const active = ${JSON.stringify(languages)}.indexOf(lang);
  const labels = ${JSON.stringify(table).replace(/</g, "\\u003c")};
  const originalText = new WeakMap(), originalAttrs = new WeakMap();
  window.roHomeLocaleSource = { text: originalText, attrs: originalAttrs };
  const translate = text => Object.hasOwn(labels, text) ? labels[text][active] : text;
  try {
    document.documentElement.lang = lang;
    for (const root of document.querySelectorAll("#splash, #sp-top, #loading")) {
      const walker = document.createTreeWalker(root, NodeFilter.SHOW_TEXT);
      for (let node = walker.nextNode(); node; node = walker.nextNode()) {
        const source = node.nodeValue;
        const key = source.trim();
        if (!key) continue;
        const next = source.replace(key, () => translate(key));
        if (next !== source) {
          originalText.set(node, source);
          node.nodeValue = next;
        }
      }
      for (const el of root.querySelectorAll("[title], [aria-label], [placeholder]")) {
        for (const attr of ["title", "aria-label", "placeholder"]) {
          const source = el.getAttribute(attr);
          if (!source) continue;
          const next = translate(source);
          if (next !== source) {
            if (!originalAttrs.has(el)) originalAttrs.set(el, {});
            originalAttrs.get(el)[attr] = source;
            el.setAttribute(attr, next);
          }
        }
      }
    }
    const langButton = document.querySelector("#sp-lang .sp-lang-btn b");
    if (langButton) langButton.textContent = lang.toUpperCase();
    if (new URL(location.href).searchParams.has("ro-update")) {
      const label = document.querySelector("#sp-play > span");
      if (label) {
        const node = label.firstChild;
        if (node) {
          if (!originalText.has(node)) originalText.set(node, node.nodeValue);
          node.nodeValue = translate("Actualizando… {p}%").replace(/\\s*\\{p\\}%/, "");
        }
      }
    }
  } finally {
    document.documentElement.classList.remove("ro-home-localizing");
  }
})();
</script>
`;
html = replace(html, '<html lang="en"', '<html lang="zh-TW"');
html = replace(html, '<meta charset="UTF-8" />', `<meta charset="UTF-8" />
    <script>document.documentElement.classList.add("ro-home-localizing")</script>
    <style>.ro-home-localizing :is(#splash .sp-logo, #splash .sp-card, #splash .sp-foot, #sp-top, #loading .loading-text){visibility:hidden}</style>`);
html = replace(html, '<!--/email_off-->', boot + '    <!--/email_off-->');
html = replace(html, `<script>
if(new URL(location.href).searchParams.has("ro-update")){
  const label=document.querySelector("#sp-play > span");
  if(label)label.textContent="更新中…";
}
</script>
`, "");
soul = replace(soul, 'function aD(t){return t.startsWith("es")?"es":t.startsWith("zh")?"zh-TW":t.startsWith("pt")?"pt-BR":t.startsWith("ja")?"ja":"en"}', choose);
soul = replace(soul, ';var u2;const Vv=', ';const Vv=');
soul = replace(soul, 'lang:aD(((u2=navigator.language)==null?void 0:u2.toLowerCase())??"")', 'lang:roInitialLocale()');
soul = replace(soul, 'if(t)return{...Vv,...JSON.parse(t)}', 'if(t){const e=JSON.parse(t);return{...Vv,...e,lang:roInitialLocale(e)}}');
soul = replace(soul, 'function hN(){var e,a;Yp=[];', 'function hN(){var e,a;const roHomeSource=window.roHomeLocaleSource;delete window.roHomeLocaleSource;Yp=[];');
soul = replace(soul, 'Yp.push({node:o,es:o.nodeValue})', 'Yp.push({node:o,es:roHomeSource?.text.get(o)??o.nodeValue})');
soul = replace(soul, 'BE.push({el:o,attr:s,es:n})', 'BE.push({el:o,attr:s,es:roHomeSource?.attrs.get(o)?.[s]??n})');
const cache = sw.match(/const SHELL = '([^']+)';/);
if (!cache) throw Error("Missing cache name");
sw = replace(sw, cache[0], "const SHELL = '" + cache[1] + "-first-paint-locale';");
const precache = sw.match(/const PRECACHE = JSON\.parse\(atob\('([^']+)'\)\);/);
if (!precache) throw Error("Missing precache");
const entries = JSON.parse(Buffer.from(precache[1], "base64").toString());
for (const [name,data] of [["index.html",html],["build/soul_linker-JI7_ZzFw.js",soul]]) {
  const entry = entries.find(x => x[0] === name);
  if (!entry) throw Error("Missing precache entry: " + name);
  entry[1] = Buffer.byteLength(data);
}
sw = replace(sw, precache[0], "const PRECACHE = JSON.parse(atob('" + Buffer.from(JSON.stringify(entries)).toString("base64") + "'));");
for (const [file, data] of [[htmlPath, html], [bundlePath, soul], [workerPath, sw]]) fs.writeFileSync(file, data);
console.log("Localized first-paint strings:", Object.keys(table).length);
