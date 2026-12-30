"use strict";
const $ = (id) => document.getElementById(id);
const headers = { "X-Unlocker": "1" };
let shown = null;

function problem(text) {
  $("error").textContent = text;
  $("error").hidden = !text;
}

async function call(url, body) {
  problem("");
  document.body.setAttribute("aria-busy", "true");
  try {
    const res = await fetch(url, body ? { method: "POST", headers, body: JSON.stringify(body) } : { headers });
    const value = await res.json();
    if (!res.ok) throw new Error(value.Error);
    return value;
  } catch (e) {
    problem(e instanceof TypeError ? "The program has stopped. Close this window and start it again." : e.message);
    return null;
  } finally {
    document.body.removeAttribute("aria-busy");
  }
}

function item(...inside) {
  const li = document.createElement("li");
  li.append(...inside);
  return li;
}

function button(text, small, run) {
  const b = document.createElement("button");
  b.type = "button";
  b.textContent = text;
  if (small) {
    const s = document.createElement("small");
    s.textContent = small;
    b.append(s);
  }
  b.onclick = run;
  return item(b);
}

const many = (n, word) => `${n} ${word}${n === 1 ? "" : "s"}`;

function choose() {
  problem("");
  $("game").hidden = true;
  $("choose").hidden = false;
}

function games(list, title) {
  $("list-title").textContent = title;
  $("looking").hidden = list.length > 0;
  $("games").replaceChildren(...list.map((g) => button(g.Name, g.Path, () => open(g.Path))));
}

function show(v) {
  if (v.Several) {
    choose();
    games(v.Several, "Games in this folder");
    return;
  }
  shown = v;
  $("choose").hidden = true;
  $("game").hidden = false;
  $("name").textContent = v.Name;
  $("where").textContent = `${v.Engine}, ${v.Path}`;
  $("done").textContent = v.Done;
  $("done").hidden = !v.Done;
  $("problem").textContent = v.Problem;
  $("problem").hidden = !v.Problem;

  $("work").hidden = !!v.Problem;
  $("state").textContent = v.New ? `${v.New} still closed` : "Everything found is open";
  const counts = [[v.Pictures, "picture"], [v.Scenes, "scene"], [v.Marks, "mark"]].filter((c) => c[0]);
  $("counts").replaceChildren(...counts.map(([n, word]) => {
    const big = document.createElement("strong");
    big.textContent = n;
    return item(big, n === 1 ? word : word + "s");
  }));
  $("found").textContent = v.Found && v.Found.includes(" left ") || v.Found.includes("not understood") ? `Found: ${v.Found}.` : "";

  const notes = [...(v.Notes || [])];
  if (v.Marks) notes.push("Marks are notes the game keeps, such as \"ending 2 was reached\". The story may look at them too and may then change a little. Undo takes that back.");
  $("notes").replaceChildren(...notes.map((n) => item(n)));

  const places = v.Saves || [];
  const list = places.length ? places.map((s) => `${s.Path} (${many(s.Files, "file")})`) : v.Looked || [];
  $("saves").hidden = !list.length;
  $("saves").querySelector("summary").textContent = places.length ? "Where its saves are" : "Where it looked for saves";
  $("saves").querySelector("ul").replaceChildren(...list.map((s) => item(s)));
  $("files").hidden = !(v.Files || []).length;
  $("files").querySelector("ul").replaceChildren(...(v.Files || []).map((f) => item(f)));
  const backups = v.Backups || [];
  $("kept").hidden = !backups.length;
  $("kept").querySelector("summary").textContent = many(backups.length, "backup") + " of this game";
  $("kept").querySelector("ul").replaceChildren(...backups.map((b) => {
    const li = button("Put back", "", () => putBack(b));
    li.firstChild.className = "plain";
    li.prepend(`${new Date(b.Made).toLocaleString()}, ${many(b.Files, "file")}, ${b.Kind}`);
    return li;
  }));

  $("unlock").disabled = !v.New;
  $("undo").disabled = !v.CanUndo;
  $("copy").disabled = !places.length;
  $("again").disabled = false;
}

async function open(p) {
  const v = await call("api/open", { Path: p });
  if (v) show(v);
}

async function change(url, body) {
  document.querySelectorAll("#game button:not(#back)").forEach((b) => (b.disabled = true));
  $("done").hidden = true;
  const v = await call(url, { Path: shown.Path, ...body });
  if (v) return show(v);
  // Show the game as it is now, and keep saying what went wrong.
  const why = $("error").textContent;
  const now = await call("api/open", { Path: shown.Path });
  show(now || { ...shown, Done: "" });
  problem(why);
}

$("unlock").onclick = () => change("api/unlock", {});
$("copy").onclick = () => change("api/backup", {});
$("again").onclick = () => change("api/open", {});
$("undo").onclick = () => {
  const full = shown.SavedSince;
  if (full && !confirm("The game has saved since. Undo takes that play back too. The newer saves are kept as a backup. Go on?")) return;
  change("api/undo", { Full: full });
};
function putBack(b) {
  if (confirm("Take the saves of this game back to this moment? What you have now is kept as a backup.")) change("api/undo", { ID: b.ID, Full: true });
}
$("backups").onclick = () => call("api/backups", {});
$("back").onclick = choose;
$("by-path").onsubmit = (e) => {
  e.preventDefault();
  open($("path").value);
};

async function browse(p) {
  const l = await call("api/folder?path=" + encodeURIComponent(p));
  if (!l) return;
  $("browser").hidden = false;
  $("here").textContent = l.Path;
  const list = [];
  if (l.Path) {
    list.push(button("Up one folder", "", () => browse(l.Parent)));
    list.push(button("Open this folder as a game", "", () => open(l.Path)));
  }
  for (const f of l.Folders) {
    const li = button(f.Game ? f.Name + " (open this game)" : f.Name, "", () => (f.Game ? open(f.Path) : browse(f.Path)));
    if (f.Game) li.firstChild.className = "is-game";
    list.push(li);
  }
  $("folders").replaceChildren(...list);
}
$("browse").onclick = () => browse("");

(async () => {
  const list = await call("api/games");
  if (!list) return;
  $("version").textContent = list.Version;
  $("looking").textContent = "None found in Steam, itch, Downloads, Desktop, Documents or Games.";
  games(list.Games, "Games found");
  if (list.First) open(list.First);
})();

// The program stops when this connection has been gone for a while.
(async () => {
  for (;;) {
    try {
      const reader = (await fetch("api/stay", { headers })).body.getReader();
      while (!(await reader.read()).done);
    } catch { /* try again: the computer may have been asleep */ }
    await new Promise((done) => setTimeout(done, 2000));
  }
})();
