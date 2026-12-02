// ui.js — pure DOM rendering helpers. Each renderer takes its callbacks
// explicitly; no module state, no rpc/state mutation.
import { openUrl, openPath } from "./api.js";
import { once } from "./busy.js";

// el(tag, attrs, ...children) builds and returns a DOM node.
function el(tag, attrs, ...children) {
  const n = document.createElement(tag);
  if (attrs) {
    if (attrs.class) n.className = attrs.class;
    if (attrs.on) Object.assign(n, attrs.on);
    for (const [k, v] of Object.entries(attrs)) {
      if (k === "class" || k === "on" || v == null) continue;
      n.setAttribute(k, v);
    }
  }
  for (const c of children) {
    if (c == null) continue;
    n.append(typeof c === "string" ? document.createTextNode(c) : c);
  }
  return n;
}

// durationFmt turns seconds into "M:SS" / "H:MM:SS" or "".
function durationFmt(s) {
  if (!s || s < 0) return "";
  s = Math.round(s);
  const h = Math.floor(s / 3600);
  const m = Math.floor((s % 3600) / 60);
  const sec = s % 60;
  const pad = (x) => String(x).padStart(2, "0");
  return h ? `${h}:${pad(m)}:${pad(sec)}` : `${m}:${pad(sec)}`;
}

// thumbFor returns an <img> for an http(s) url, else a placeholder.
function thumbFor(url, alt) {
  if (url && /^https?:/i.test(url)) {
    const img = el("img", { alt: alt || "", loading: "lazy", src: url });
    img.onerror = () => {
      const parent = img.parentNode;
      img.remove();
      if (parent) parent.append(el("div", {}, "▶"));
    };
    return img;
  }
  return el("div", {}, "▶");
}

// cardFor renders a result item. opts.onDownload(item, isPlaylist) and
// opts.onOpen(url). When the browse is a playlist, a "Playlist" button is added.
function cardFor(item, opts) {
  const sub =
    item.channel || item.uploader
      ? `${item.channel || item.uploader} · ${durationFmt(item.duration)}`
      : durationFmt(item.duration);

  const actions = el("div", { class: "card-actions" });
  const dl = el("button", { class: "primary" }, "Download");
  dl.onclick = () => once(dl, () => opts.onDownload(item, false));
  actions.append(dl);

  if (opts.isPlaylist) {
    const play = el("button", {}, "Whole playlist");
    play.onclick = () => once(play, () => opts.onDownload(item, true));
    actions.append(play);
  }
  if (item.url && /^https?:/i.test(item.url)) {
    const open = el("button", { title: "Open on the website" }, "Open");
    open.onclick = () => once(open, () => opts.onOpen(item.url));
    actions.append(open);
  }

  return el("div", { class: "card" },
    el("div", { class: "card-thumb" }, thumbFor(item.thumbnail, item.title)),
    el("div", { class: "card-title" }, item.title || item.id || "Untitled"),
    el("div", { class: "card-sub" }, sub || " "),
    actions,
  );
}

// gridFrom renders a Browse into a container, clearing it first.
function gridFrom(container, browse, opts) {
  container.innerHTML = "";
  if (!browse || !browse.items || browse.items.length === 0) return;
  for (const item of browse.items) {
    container.append(cardFor(item, opts));
  }
}

// jobView renders a single job record. opts.onCancel(id, btn), opts.openPath(path).
function jobView(job, opts) {
  const row = el("li", { class: "job" });
  const stateClass =
    job.status === "done" ? "state-done"
    : job.status === "error" ? "state-error"
    : job.status === "cancelled" ? "state-cancelled"
    : "state-running";

  let stateLabel = job.status;
  if (job.status === "running") {
    stateLabel = `${Math.round(job.percent || 0)}% ${job.eta || ""} ${job.speed || ""}`.trim();
  }

  row.append(
    el("div", { class: "job-head" },
      el("div", {},
        el("div", { class: "job-title" }, job.title || job.url || job.id),
        el("div", { class: "job-meta" }, job.url || ""),
      ),
      el("div", { class: `job-state ${stateClass}` }, stateLabel),
    ),
  );

  const running = job.status === "running" || job.status === "starting";
  const actions = el("div", { class: "job-actions" });
  if (running) {
    row.append(el("div", { class: "progress" },
      el("span", { style: `width:${job.percent || 0}%` })));
    const cancel = el("button", {}, "Cancel");
    cancel.onclick = () => opts.onCancel(job.id, cancel);
    actions.append(cancel);
  } else {
    if (job.file) {
      const open = el("button", {}, "Open file");
      open.onclick = () => once(open, () => opts.openPath(job.file));
      actions.append(open);
    }
    if (opts.onDelete) {
      const del = el("button", {}, "Delete");
      del.onclick = () => opts.onDelete(job.id, del);
      actions.append(del);
    }
  }
  if (actions.children.length) row.append(actions);
  if (job.error) {
    row.append(el("div", { class: "job-meta mini", style: "color:var(--err)" }, job.error));
  }
  return row;
}

// baseName returns the final path component for display.
function baseName(path) {
  const parts = String(path || "").split(/[\\/]/);
  return parts[parts.length - 1] || path || "";
}

// downloadedCard renders one persisted completed file with thumbnail, caption,
// Open, Show in Finder, and Delete file actions.
function downloadedCard(rec, opts) {
  const caption = rec.caption || rec.title || baseName(rec.file) || "Untitled";
  const actions = el("div", { class: "dl-actions" });

  const open = el("button", { class: "primary" }, "Open");
  open.onclick = () => opts.openPath(rec.file, open);
  actions.append(open);

  const reveal = el("button", {}, "Show in Finder");
  reveal.onclick = () => opts.revealPath(rec.file, reveal);
  actions.append(reveal);

  const del = el("button", { class: "danger" }, "Delete file");
  del.onclick = () => opts.onDeleteFile(rec, del);
  actions.append(del);

  return el("article", { class: "dl-card" },
    el("div", { class: "dl-thumb" }, thumbFor(rec.thumb, caption)),
    el("div", { class: "dl-body" },
      el("div", { class: "dl-caption", title: caption }, caption),
      el("div", { class: "dl-file", title: rec.file || "" }, baseName(rec.file)),
      el("div", { class: "dl-path", title: rec.folder || "" }, rec.folder || ""),
      actions,
    ),
  );
}

// formatRow renders one selectable format. onPick(formatId) selects it.
function formatRow(fmt, selected, onPick) {
  const res = fmt.height ? `${fmt.height}p` : "audio";
  const tags = [];
  if (fmt.hasAudio) tags.push(fmt.language || "audio");
  if (fmt.hasVideo && fmt.vcodec && fmt.vcodec !== "none") tags.push(fmt.vcodec);
  const row = el(
    "div",
    { class: "format-row" + (selected ? " selected" : "") },
    el("span", { class: "badge2" }, res),
    el("span", {}, fmt.id || ""),
    el("span", { style: "flex:1" }, (tags.join(" · ") || fmt.note || "").trim() || " "),
  );
  row.dataset.fid = fmt.id;
  row.onclick = () => onPick(fmt.id);
  return row;
}

export {
  el,
  durationFmt,
  cardFor,
  gridFrom,
  jobView,
  downloadedCard,
  formatRow,
  // re-export the side-effecting openers so callers can reach them through ui
  openUrl,
  openPath,
};
