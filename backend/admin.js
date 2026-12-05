"use strict";
const byId = id => document.getElementById(id);
const el = (tag, className, value) => {
  const node = document.createElement(tag);
  if (className) node.className = className;
  if (value !== undefined) node.textContent = value;
  return node;
};
const errors = {
  key:"登入金鑰不正確，或後端已重新啟動。", origin:"請直接從這台電腦開啟管理台。",
  database:"目前無法讀取資料庫，請查看後端日誌。",
  reportsUnavailable:"檢舉資料表未就緒。請查看後端日誌中的 admin_schema.sql 指示。",
  conflict:"狀態已更新或不符合操作條件。請重新整理。",
  replayMissing:"這場沒有可用重播，已過保留期或舊版本未保留。",
  viewers:"目前已有兩個重播檢視器。請稍後重試。",
  viewer:"無法啟動重播檢視器，請查看後端日誌。"
};
const states = {open:"待處理",reviewed:"已審閱",dismissed:"已駁回",queued:"等待中",working:"驗證中",verified:"通過",rejected:"未通過",failed:"驗證失敗"};
const verdicts = {replay_match:"重播相符",replay_mismatch:"重播與回報不符",worker_failed:"驗證器未完成",worker_retry:"等待自動重試",admin_retry:"管理員已重新排程"};
const dt = new Intl.DateTimeFormat("zh-TW",{dateStyle:"short",timeStyle:"short"});
const stamp = s => s ? dt.format(new Date(s)) : "—";
let secret = "", selected = "reports", generation = 0;
function notice(message, error = false) {
  const node = byId("notice");
  node.textContent = message || "";
  node.hidden = !message;
  node.classList.toggle("error", error);
}
async function api(path, method = "GET") {
  const key = secret;
  const response = await fetch("/console/" + path, {method,credentials:"omit",cache:"no-store",headers:{Authorization:"Bearer " + key}});
  const data = await response.json().catch(() => null);
  if (!response.ok) {
    if (response.status === 401 && secret === key) logout();
    throw new Error(errors[data?.error] || "連線失敗，請確認後端仍在執行。");
  }
  return data;
}
function button(label, fn) {
  const b = el("button","",label);
  b.type = "button";
  b.addEventListener("click", async () => {
    b.disabled = true;
    try { await fn(b); } catch (e) { notice(e.message,true); } finally { b.disabled = false; }
  });
  return b;
}
function renderStatus(data) {
  byId("version").textContent = data.version + " · 啟動於 " + stamp(data.startedAt);
  const box = byId("metrics");
  box.replaceChildren();
  const fields = [["MariaDB", "已連線"],["瀏覽器驗證環境",data.browser?"已偵測":"未偵測",!data.browser],
    ["待處理檢舉", data.metrics.openReports],["無盡塔待驗證", data.metrics.towerQueue],["競技場待驗證", data.metrics.arenaQueue]];
  for (const [label, value, bad] of fields) {
    const card = el("div","metric");
    card.append(el("span","muted",label),el("strong",bad || value === null?"warn":"",value ?? "未就緒"));
    box.append(card);
  }
}
function entry(title, state, info, body) {
  const line = el("div","row"), left = el("div"), head = el("div","row-title",title), actions=el("div","flex");
  head.append(el("span","state",states[state] || state));
  left.append(head,el("p","muted",info));
  if (body) left.append(el("p","",body));
  line.append(left,actions);
  return {line,actions};
}
function renderReports(rows) {
  const parent = byId("report-list");
  parent.replaceChildren();
  if (!rows.length) parent.append(el("p","empty","沒有符合條件的檢舉。"));
  for (const row of rows) {
    const {line,actions} = entry("#"+row.ID+" · "+row.Reporter+" → "+row.Target,row.State,
      "帳號 "+row.ReporterID+" → "+row.TargetID+" · "+stamp(row.CreatedAt)+(row.ReviewedAt?" · 處理於 "+stamp(row.ReviewedAt):""),
      row.Reason || "（未填原因）");
    for (const [state,label] of row.State === "open" ? [["reviewed","標記已審閱"],["dismissed","駁回"]] : [["open","重新開啟"]]) {
      actions.append(button(label,async () => {
        await api("reports/"+row.ID+"/"+state,"POST");
        await refresh();
        notice("已更新檢舉狀態。");
      }));
    }
    parent.append(line);
  }
}
function renderTower(rows) {
  const parent = byId("tower-list");
  parent.replaceChildren();
  if (!rows.length) parent.append(el("p","empty","目前沒有驗證場次。"));
  for (const row of rows) {
    const {line,actions} = entry("#"+row.ID+" · "+(row.Mode === "floors"?"逐層模式":"一般模式")+" · 第 "+row.Wave+" 層開始",row.State,
      stamp(row.CreatedAt)+" · 驗證 "+row.Attempts+" 次"+(row.Verdict?" · "+(verdicts[row.Verdict]||row.Verdict):""));
    if (row.HasReplay) actions.append(button("取得重播連結",async b => {
      const {url} = await api("tower/"+row.ID+"/view","POST");
      if (!/^http:\/\/127\.0\.0\.1:\d+\/\?demo=/.test(url)) throw new Error("重播連結無效。");
      const a = el("a","button","在新分頁開啟重播");
      a.href=url; a.target="_blank"; a.rel="noopener noreferrer";
      b.replaceWith(a); a.focus();
    }));
    if (row.CanRetry) actions.append(button("重新驗證",async () => {
      await api("tower/"+row.ID+"/retry","POST");
      await refresh();
      notice("已重新排入驗證。");
    }));
    if (!row.HasReplay) actions.append(el("span","muted","無重播"));
    parent.append(line);
  }
}
async function refresh(status) {
  if (!secret) return;
  const epoch = ++generation;
  const which = selected;
  const filter = byId("filter").value;
  try {
    const data = status || await api("status");
    if (generation !== epoch) return;
    renderStatus(data);
    const rows = await api(which === "reports"?"reports?state="+encodeURIComponent(filter):"tower");
    if (generation !== epoch) return;
    if (which === "reports") renderReports(rows); else renderTower(rows);
    notice("");
  } catch (e) {
    if (generation === epoch) {
      byId(which === "reports"?"report-list":"tower-list").replaceChildren();
      notice(e.message,true);
    }
  }
}
function logout() {
  ++generation;
  secret = "";
  byId("key").value = "";
  byId("dashboard").hidden = true;
  byId("login").hidden = false;
  for (const id of ["report-list","tower-list","metrics"]) byId(id).replaceChildren();
  notice("");
}
byId("signin").addEventListener("submit",async event => {
  event.preventDefault();
  const submit = event.currentTarget.querySelector("button");
  submit.disabled = true;
  const input = byId("key");
  secret = input.value.trim();
  input.value = "";
  try {
    const data = await api("status");
    byId("login").hidden = true;
    byId("dashboard").hidden = false;
    await refresh(data);
  } catch (e) { notice(e.message,true); } finally { submit.disabled = false; }
});
byId("logout").addEventListener("click",logout);
byId("refresh").addEventListener("click",() => refresh());
byId("filter").addEventListener("change",() => refresh());
for (const tab of document.querySelectorAll(".tabs button")) tab.addEventListener("click",() => {
  selected=tab.dataset.tab;
  for (const b of document.querySelectorAll(".tabs button")) {
    b.classList.toggle("active",b===tab);
    byId(b.dataset.tab).hidden=b!==tab;
  }
  refresh();
});
