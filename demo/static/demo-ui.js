// demo-ui.js — the demo's own behaviour layered on top of the generic broker.
//
// The reusable broker (pkg/runtime/gohtmxelm-broker.js) knows nothing about
// this app's store, optimistic locking, or teaching UI. It only emits
// `gohtmxelm:*` DOM events. Everything app-specific lives here:
//   • mirror Elm STATE_SET writes to the Go store with optimistic versioning
//   • track per-key versions + the global seq from the store SSE stream
//   • drive the HTMX store-refresh / stopwatch-controls re-renders
//   • render the activity log, SSE status pill, and row-flash animation

(function () {
  const storeVersions = new Map();
  let storeSeq = 0;

  // ── Route Elm state writes to the right endpoint ──────────────────────────
  // The host maps shared-state keys to server endpoints. "statementRange" is a
  // range-picker command (a JSON string), not a KV write.
  document.addEventListener("gohtmxelm:state-set", (e) => {
    const { key, value, source } = e.detail;
    if (key === "statementRange") return postRange(value);
    if (key === "latticeCommand") return postLatticeCommand(value, source);
    if (key === "butterflyCommand") return postButterflyCommand(value, source);
    const body = typeof value === "string" ? value : JSON.stringify(value);
    const version = storeVersions.get(key) || 0;
    log("elm", "go", `STATE_SET ${key} from ${source}`);
    fetch("/api/store", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ key, value: body, source, version }),
    })
      .then((res) => {
        if (res.status === 409) {
          log("go", "broker", `409 conflict on "${key}" — SSE will correct`);
        }
      })
      .catch((err) => console.warn("store sync failed", err));
  });

  // The picker sends a JSON string ({"preset":"15m"} or {"from":...,"to":...}).
  function postRange(value) {
    let payload;
    try {
      payload = typeof value === "string" ? JSON.parse(value) : value;
    } catch (err) {
      return console.warn("invalid statementRange payload", value, err);
    }
    const desc = payload.relUnit ? `last ${payload.relValue} ${payload.relUnit}` : `${payload.from}..${payload.to}`;
    log("elm", "go", `range → ${desc}`);
    fetch("/api/statement/range", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(payload),
    }).catch((err) => console.warn("range post failed", err));
  }

  function postLatticeCommand(value, source) {
    let command;
    try {
      command = typeof value === "string" ? JSON.parse(value) : value;
    } catch (err) {
      return console.warn("invalid latticeCommand payload", value, err);
    }
    command.source = "elm";
    log("elm", "go", `lattice ${command.action || "command"} from ${source}`);
    fetch("/api/lattice/command", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ command }),
    }).catch((err) => console.warn("lattice command failed", err));
  }

  function postButterflyCommand(value, source) {
    let command;
    try {
      command = typeof value === "string" ? JSON.parse(value) : value;
    } catch (err) {
      return console.warn("invalid butterflyCommand payload", value, err);
    }
    command.source = "elm";
    log("elm", "go", `butterfly ${command.action || "command"} from ${source}`);
    fetch("/api/butterfly/command", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ command }),
    }).catch((err) => console.warn("butterfly command failed", err));
  }

  // ── React to forwarded SSE ────────────────────────────────────────────────
  document.addEventListener("gohtmxelm:sse", (e) => {
    const { event, data } = e.detail;
    if (event === "store-hydrate") return applyStore(data, false);
    if (event === "store-change") return applyStore(data, true);
    if (event === "stopwatch-state") return applyStopwatch(data);
    if (event === "statement-range-change") return applyStatementRange(data);
    if (event === "auth-presence") return applyAuthPresence(data);
    if (event === "lattice-state") return applyLattice(data);
    if (event === "butterfly-state") return applyButterfly(data);
  });

  function applyLattice(data) {
    if (!data || typeof data !== "object") return;
    log("sse", "htmx", `LATTICE seq=${data.seq} via=${data.lastSource || "?"}`);
    if (window.htmx) window.htmx.trigger(document.body, "lattice-change");
  }

  function applyButterfly(data) {
    if (!data || typeof data !== "object") return;
    log("sse", "htmx", `BUTTERFLY seq=${data.seq} palette=${data.palette?.name || "?"}`);
    if (window.htmx) window.htmx.trigger(document.body, "butterfly-change");
  }

  function applyAuthPresence(data) {
    const state = data && data.state ? data.state : "offline";
    const email = data && data.email ? ` ${data.email}` : "";
    log("sse", "htmx", `AUTH_PRESENCE ${state}${email}`);
    if (window.htmx) window.htmx.trigger(document.body, "auth-presence");
  }

  function applyStatementRange(data) {
    const label = data && data.label ? data.label : "range";
    const count = data && typeof data.count === "number" ? data.count : "?";
    log("sse", "htmx", `STATEMENT_RANGE ${label} (${count})`);
    if (window.htmx) window.htmx.trigger(document.body, "statement-range-change");
  }

  function applyStore(data, isDelta) {
    if (!data || typeof data !== "object") return;
    const { key, source, deleted, version, seq } = data;
    if (isDelta && seq !== undefined && seq <= storeSeq) return; // stale redelivery
    if (seq !== undefined) storeSeq = Math.max(storeSeq, seq);
    if (deleted) storeVersions.delete(key);
    else if (version !== undefined) storeVersions.set(key, version);

    if (isDelta) {
      const verb = deleted ? "STORE_DELETE" : "STORE_CHANGE";
      log("sse", "elm", `${verb} key="${key}" by=${source || "?"}`);
      flashStoreRow(key);
    } else {
      log("sse", "broker", `hydrate key="${key}"`);
    }

    const storeEl = document.getElementById("store-entries");
    if (storeEl && window.htmx) window.htmx.trigger(storeEl, "store-refresh");
  }

  function applyStopwatch(snap) {
    const running = !!(snap && snap.running);
    const laps = snap && Array.isArray(snap.laps) ? snap.laps : [];
    log("sse", "elm", `STOPWATCH_SNAPSHOT running=${running} laps=${laps.length}`);
    if (window.htmx) window.htmx.trigger(document.body, "stopwatch-state-change");
  }

  // ── Lifecycle + teaching UI ───────────────────────────────────────────────
  document.addEventListener("gohtmxelm:mounted", (e) => log("broker", e.detail.islandId, "mounted island"));
  document.addEventListener("gohtmxelm:source-open", () => setSseStatus(true));
  document.addEventListener("gohtmxelm:source-error", () => {
    setSseStatus(false);
    log("sse", "broker", "stream error — reconnecting in 3s");
  });
  document.addEventListener("gohtmxelm:htmx-swap", (e) =>
    log("elm", "htmx", `HTMX_SWAP → ${e.detail.url} into ${e.detail.selector}`)
  );
  document.addEventListener("gohtmxelm:htmx-after-swap", (e) =>
    log("htmx", "elm", `afterSwap → #${e.detail.targetId} from ${e.detail.url}`)
  );
  document.addEventListener("gohtmxelm:imui-command", (e) =>
    log("imui", "go", `canvas ${e.detail.command?.action || "command"}`)
  );

  // Datastar owns its own island; these only narrate its activity in the log.
  document.addEventListener("datastar-fetch", (e) => {
    const type = e.detail?.type || "unknown";
    const tag = e.detail?.el?.tagName?.toLowerCase() || "element";
    log("datastar", "go", `${type} from ${tag}`);
  });
  document.addEventListener("datastar-signal-patch", (e) => {
    const keys = Object.keys(e.detail || {}).join(", ") || "signals";
    log("datastar", "dom", `signal patch: ${keys}`);
  });

  // ── Interaction example extras ────────────────────────────────────────────
  // Generic overlay open/close/focus behaviour lives in the reusable
  // gohtmxelm-interactions runtime. The demo script only owns example-specific
  // notification actions.
  document.addEventListener("click", (e) => {
    const dismissToast = e.target.closest("[data-call-dismiss-toast]");
    if (dismissToast) {
      e.preventDefault();
      const target = document.querySelector(dismissToast.dataset.callDismissToast);
      if (target) target.innerHTML = "";
      return;
    }

    const action = e.target.closest("[data-call-action]");
    if (action) {
      e.preventDefault();
      runCallableAction(action.dataset.callAction);
    }
  });

  function setCallStatus(selector, text, good = true) {
    window.GoHTMXElmInteractions?.setStatus(selector, text, good);
  }

  let errorCount = 0;
  let liveState = 0;
  let uploadsOnline = true;

  function runCallableAction(action) {
    if (action === "error-banner") return showErrorBanner();
    if (action === "live-status") return cycleLiveStatus();
    if (action === "upload-broadcast") return toggleUploads();
  }

  function showErrorBanner() {
    errorCount += 1;
    const layer = document.getElementById("toast-layer");
    if (!layer) return;
    const toast = document.createElement("div");
    toast.className = "call-toast error";
    toast.innerHTML = `<div class="call-toast-head"><p>Upload ${errorCount} failed. Retrying is safe.</p><button type="button">x</button></div>`;
    toast.querySelector("button").addEventListener("click", () => toast.remove());
    layer.append(toast);
    setCallStatus("#call-status-error", `stacked error #${errorCount}`, false);
    setTimeout(() => toast.remove(), 3200);
  }

  function cycleLiveStatus() {
    const states = [
      ["Connecting", "Opening SSE channel"],
      ["Syncing", "Receiving server patches"],
      ["Online", "All views are current"],
    ];
    const [title, body] = states[liveState % states.length];
    liveState += 1;
    upsertToast("call-live-status-toast", "status", `${title}: ${body}`);
    setCallStatus("#call-status-live", title.toLowerCase());
  }

  function toggleUploads() {
    uploadsOnline = !uploadsOnline;
    const layer = document.getElementById("toast-layer");
    if (!layer) return;
    let box = document.getElementById("call-upload-box");
    if (!box) {
      box = document.createElement("div");
      box.id = "call-upload-box";
      box.className = "call-toast";
      box.innerHTML =
        `<div class="call-upload-row">` +
        ["statement.csv", "receipts.zip", "audit-log.json"]
          .map((name) => `<div class="call-upload-pill"><span>${name}</span><b>online</b></div>`)
          .join("") +
        `</div>`;
      layer.append(box);
    }
    box.querySelectorAll(".call-upload-pill").forEach((pill) => {
      pill.classList.toggle("offline", !uploadsOnline);
      pill.querySelector("b").textContent = uploadsOnline ? "online" : "offline";
    });
    setCallStatus("#call-status-upload", uploadsOnline ? "broadcast online" : "broadcast offline", uploadsOnline);
  }

  function upsertToast(id, variant, message) {
    const layer = document.getElementById("toast-layer");
    if (!layer) return;
    let toast = document.getElementById(id);
    if (!toast) {
      toast = document.createElement("div");
      toast.id = id;
      layer.append(toast);
    }
    toast.className = `call-toast ${variant}`;
    toast.innerHTML = `<div class="call-toast-head"><p>${escapeHTML(message)}</p><button type="button">x</button></div>`;
    toast.querySelector("button").addEventListener("click", () => toast.remove());
  }

  function escapeHTML(value) {
    return String(value).replace(/[&<>"']/g, (ch) => (
      { "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" }[ch]
    ));
  }

  function registerIMUIModules() {
    if (!window.GoHTMXElmIMUI) {
      setTimeout(registerIMUIModules, 50);
      return;
    }
    window.GoHTMXElmIMUI.register("FiveWayLattice", {
      init() {
        return { state: null, hover: null };
      },
      event(model, event, api) {
        if (event.name !== "lattice-state") return;
        model.state = event.data;
        api.invalidate();
      },
      input(model, input, api) {
        if (!model.state) return;
        if (input.type === "pointermove") {
          model.hover = nearestNode(model.state, input.position, api.canvas);
          api.invalidate();
        }
        if (input.type === "pointerup") {
          const hit = nearestNode(model.state, input.position, api.canvas);
          if (hit) api.command({ action: "select-node", node: hit.id, source: "imui" });
        }
        if (input.type === "keydown" && input.key === "a") {
          api.command({ action: "add-node", source: "imui" });
        }
        if (input.type === "keydown" && ["h", "j", "k", "l"].includes(input.key)) {
          api.command({ action: "select-node", node: input.key, source: "imui" });
        }
      },
      draw(model, api) {
        drawLattice(model, api);
      },
    });
    window.GoHTMXElmIMUI.register("OrigamiButterfly", {
      init() {
        return { state: null, hover: null, raf: 0 };
      },
      event(model, event, api) {
        if (event.name !== "butterfly-state") return;
        model.state = event.data;
        api.invalidate();
      },
      input(model, input, api) {
        if (input.type === "pointermove") {
          model.hover = input.position;
          api.invalidate();
        }
        if (input.type === "pointerup") {
          const rect = api.canvas.getBoundingClientRect();
          api.command({
            action: "set-target",
            source: "imui",
            x: clamp(input.position.x / rect.width, 0.06, 0.94),
            y: clamp(input.position.y / rect.height, 0.08, 0.92),
          });
        }
        if (input.type === "keydown" && input.key === " ") {
          api.command({ action: "toggle-flight", source: "imui" });
        }
        if (input.type === "keydown" && input.key === "c") {
          api.command({ action: "cycle-palette", source: "imui" });
        }
      },
      draw(model, api) {
        drawButterfly(model, api);
        if (model.state?.flying) api.invalidate();
      },
    });
  }

  function nearestNode(state, position, canvas) {
    const rect = canvas.getBoundingClientRect();
    const radius = 28;
    let best = null;
    let bestDist = radius * radius;
    for (const node of state.nodes || []) {
      const x = node.x * rect.width;
      const y = node.y * rect.height;
      const dx = position.x - x;
      const dy = position.y - y;
      const d = dx * dx + dy * dy;
      if (d <= bestDist) {
        bestDist = d;
        best = node;
      }
    }
    return best;
  }

  function drawLattice(model, api) {
    const { ctx, canvas, dpr } = api;
    const w = canvas.width / dpr;
    const h = canvas.height / dpr;
    ctx.clearRect(0, 0, w, h);
    ctx.fillStyle = "#f8fafc";
    ctx.fillRect(0, 0, w, h);

    if (!model.state) {
      ctx.fillStyle = "#64748b";
      ctx.font = "14px system-ui, sans-serif";
      ctx.fillText("Waiting for lattice-state over SSE", 24, 36);
      return;
    }

    const nodes = new Map((model.state.nodes || []).map((n) => [n.id, n]));
    ctx.lineWidth = 3;
    ctx.strokeStyle = "#94a3b8";
    for (const edge of model.state.edges || []) {
      const from = nodes.get(edge.from);
      const to = nodes.get(edge.to);
      if (!from || !to) continue;
      ctx.beginPath();
      ctx.moveTo(from.x * w, from.y * h);
      ctx.lineTo(to.x * w, to.y * h);
      ctx.stroke();
    }

    for (const node of model.state.nodes || []) {
      const x = node.x * w;
      const y = node.y * h;
      const hot = model.hover && model.hover.id === node.id;
      ctx.beginPath();
      ctx.arc(x, y, hot ? 25 : 21, 0, Math.PI * 2);
      ctx.fillStyle = node.selected ? "#0ea5e9" : "#ffffff";
      ctx.strokeStyle = hot ? "#155e75" : "#0ea5e9";
      ctx.lineWidth = hot ? 4 : 2;
      ctx.fill();
      ctx.stroke();
      ctx.fillStyle = node.selected ? "#ffffff" : "#0f172a";
      ctx.font = "700 12px system-ui, sans-serif";
      ctx.textAlign = "center";
      ctx.textBaseline = "middle";
      ctx.fillText(node.label, x, y);
    }

    ctx.textAlign = "left";
    ctx.textBaseline = "alphabetic";
    ctx.fillStyle = "#475569";
    ctx.font = "12px system-ui, sans-serif";
    ctx.fillText(`IMUI canvas: h/j/k/l select, "a" adds. seq ${model.state.seq}`, 18, h - 18);
  }

  function drawButterfly(model, api) {
    const { ctx, canvas, dpr } = api;
    const w = canvas.width / dpr;
    const h = canvas.height / dpr;
    ctx.clearRect(0, 0, w, h);
    drawPaperSky(ctx, w, h);

    if (!model.state) {
      ctx.fillStyle = "#64748b";
      ctx.font = "14px system-ui, sans-serif";
      ctx.fillText("Waiting for butterfly-state over SSE", 24, 36);
      return;
    }

    const flock = Array.isArray(model.state.butterflies) && model.state.butterflies.length
      ? model.state.butterflies
      : [model.state];
    flock.forEach((paper, index) => {
      const flight = flightLeg(paper, model.state.flying);
      drawFlightPath(ctx, paper, w, h, flight.progress, index, flight.path);
    });
    drawTarget(ctx, model.state.to.x * w, model.state.to.y * h, model.hover);

    flock.forEach((paper, index) => {
      const flight = flightLeg(paper, model.state.flying);
      const t = flight.progress;
      const p = bezierPoint(flight.path, t);
      const x = p.x * w;
      const y = p.y * h;
      const angle = pathAngle(flight.path, t);
      const phase = paper.phase || index * 0.71;
      const clock = model.state.flying ? performance.now() : (paper.pausedAtMs || model.state.pausedAtMs || Date.now());
      const flap = Math.sin((clock / 115) + phase + t * Math.PI * 8);
      const morph = 0.5 + 0.5 * Math.sin((t * Math.PI * 2.4) + phase);
      const fold = clamp(0.34 + (paper.foldBias || 0.5) * 0.24 + 0.28 * flap, 0.16, 0.92);
      const palette = livePalette(paper.palette || model.state.palette, t + index * 0.037);
      const baseSize = 24 * (paper.size || 1) + 8 * Math.sin(t * Math.PI);

      ctx.save();
      ctx.translate(x, y);
      ctx.rotate(angle + 0.18 * Math.sin(phase + t * Math.PI * 3));
      drawOrigamiButterfly(ctx, palette, fold, baseSize, {
        wingScale: paper.wingScale || 1,
        tailScale: paper.tailScale || 1,
        morph,
        phase,
      });
      ctx.restore();
    });

    ctx.fillStyle = "#475569";
    ctx.font = "12px system-ui, sans-serif";
    ctx.fillText(`IMUI canvas: click a destination, space toggles pause/start, c changes colours. ${flock.length} origami butterflies, seq ${model.state.seq}`, 18, h - 18);
  }

  function drawPaperSky(ctx, w, h) {
    const grad = ctx.createLinearGradient(0, 0, 0, h);
    grad.addColorStop(0, "#f0f9ff");
    grad.addColorStop(0.58, "#fff7ed");
    grad.addColorStop(1, "#f8fafc");
    ctx.fillStyle = grad;
    ctx.fillRect(0, 0, w, h);
    ctx.strokeStyle = "rgba(148, 163, 184, .18)";
    ctx.lineWidth = 1;
    for (let x = 24; x < w; x += 32) {
      ctx.beginPath();
      ctx.moveTo(x, 0);
      ctx.lineTo(x - h * 0.2, h);
      ctx.stroke();
    }
  }

  function drawFlightPath(ctx, state, w, h, progress, index = 0, activePath = null) {
    const pts = activePath || state.waypoints || [state.from, state.to];
    ctx.save();
    ctx.setLineDash([8, 8]);
    ctx.lineWidth = index === 0 ? 2 : 1;
    ctx.strokeStyle = index === 0 ? "rgba(15, 23, 42, .22)" : "rgba(15, 23, 42, .10)";
    ctx.beginPath();
    for (let i = 0; i <= 80; i += 1) {
      const p = bezierPoint(pts, i / 80);
      if (i === 0) ctx.moveTo(p.x * w, p.y * h);
      else ctx.lineTo(p.x * w, p.y * h);
    }
    ctx.stroke();
    ctx.setLineDash([]);
    ctx.strokeStyle = index === 0 ? "#f97316" : "rgba(249, 115, 22, .34)";
    ctx.lineWidth = index === 0 ? 3 : 1.5;
    ctx.beginPath();
    for (let i = 0; i <= Math.max(1, Math.round(progress * 80)); i += 1) {
      const p = bezierPoint(pts, i / 80);
      if (i === 0) ctx.moveTo(p.x * w, p.y * h);
      else ctx.lineTo(p.x * w, p.y * h);
    }
    ctx.stroke();
    ctx.restore();
  }

  function drawTarget(ctx, x, y, hover) {
    ctx.save();
    const near = hover && Math.hypot(hover.x - x, hover.y - y) < 36;
    ctx.strokeStyle = near ? "#0ea5e9" : "#64748b";
    ctx.lineWidth = near ? 3 : 2;
    ctx.beginPath();
    ctx.arc(x, y, near ? 16 : 12, 0, Math.PI * 2);
    ctx.moveTo(x - 24, y);
    ctx.lineTo(x + 24, y);
    ctx.moveTo(x, y - 24);
    ctx.lineTo(x, y + 24);
    ctx.stroke();
    ctx.restore();
  }

  function drawOrigamiButterfly(ctx, palette, fold, size, shape = {}) {
    const morph = shape.morph || 0.5;
    const wingScale = shape.wingScale || 1;
    const tailScale = shape.tailScale || 1;
    const left = -1;
    const right = 1;
    drawWing(ctx, left, palette.forewing, palette.fold, fold, size, wingScale, morph);
    drawWing(ctx, right, palette.forewing, palette.fold, fold, size, wingScale, 1 - morph);
    drawHindWing(ctx, left, palette.hindwing, palette.fold, fold, size, tailScale, 1 - morph);
    drawHindWing(ctx, right, palette.hindwing, palette.fold, fold, size, tailScale, morph);
    drawOrigamiBody(ctx, palette, fold, size, morph);
    ctx.strokeStyle = mixHex(palette.body, palette.fold, 0.45);
    ctx.lineWidth = 1.4;
    ctx.beginPath();
    ctx.moveTo(-2, -size * 0.62);
    ctx.quadraticCurveTo(-size * 0.55, -size * 1.04, -size * 0.86, -size * 1.18);
    ctx.moveTo(2, -size * 0.62);
    ctx.quadraticCurveTo(size * 0.55, -size * 1.04, size * 0.86, -size * 1.18);
    ctx.stroke();
  }

  function drawOrigamiBody(ctx, palette, fold, size, morph) {
    const top = -size * (0.72 + morph * 0.10);
    const waist = -size * (0.04 + fold * 0.06);
    const bottom = size * (0.82 + (1 - morph) * 0.18);
    const halfTop = size * (0.16 + fold * 0.05);
    const halfMid = size * (0.11 + morph * 0.08);
    const halfBottom = size * (0.08 + fold * 0.06);
    const bodyA = mixHex(palette.body, palette.forewing, 0.42);
    const bodyB = mixHex(palette.body, palette.fold, 0.55);
    const bodyC = mixHex(palette.body, palette.hindwing, 0.36);

    drawFacet(ctx, [[0, top], [-halfTop, -size * 0.38], [0, waist]], bodyA, "rgba(15,23,42,.28)");
    drawFacet(ctx, [[0, top], [halfTop, -size * 0.38], [0, waist]], bodyB, "rgba(15,23,42,.26)");
    drawFacet(ctx, [[0, waist], [-halfMid, size * 0.28], [0, bottom]], bodyB, "rgba(15,23,42,.25)");
    drawFacet(ctx, [[0, waist], [halfMid, size * 0.28], [0, bottom]], bodyC, "rgba(15,23,42,.25)");
    drawFacet(ctx, [[-halfTop, -size * 0.38], [0, waist], [-halfMid, size * 0.28]], mixHex(bodyA, bodyB, 0.5), "rgba(15,23,42,.20)");
    drawFacet(ctx, [[halfTop, -size * 0.38], [0, waist], [halfMid, size * 0.28]], mixHex(bodyB, bodyC, 0.5), "rgba(15,23,42,.20)");
    ctx.strokeStyle = "rgba(255,255,255,.52)";
    ctx.lineWidth = 1;
    ctx.beginPath();
    ctx.moveTo(0, top);
    ctx.lineTo(0, bottom);
    ctx.stroke();
  }

  function drawWing(ctx, side, fill, foldColour, fold, size, wingScale, morph) {
    ctx.save();
    ctx.scale(side, 1);
    const reach = size * (1.35 + fold * 0.76 + morph * 0.38) * wingScale;
    const peak = -size * (0.82 + morph * 0.46);
    const inner = -size * (0.26 + fold * 0.16);
    const notch = size * (0.04 + morph * 0.26);
    ctx.beginPath();
    ctx.moveTo(0, -8);
    ctx.lineTo(-reach, peak);
    ctx.lineTo(-size * (0.92 + morph * 0.28) * wingScale, notch);
    ctx.lineTo(-size * 0.32, size * (0.12 + fold * 0.16));
    ctx.closePath();
    ctx.fillStyle = fill;
    ctx.fill();
    ctx.strokeStyle = "rgba(15,23,42,.28)";
    ctx.lineWidth = 1.5;
    ctx.stroke();
    ctx.globalAlpha = 0.34 + fold * 0.34;
    drawFacet(ctx, [[0, -8], [-size * (0.92 + morph * 0.28) * wingScale, notch], [-reach, peak]], foldColour, "transparent");
    ctx.globalAlpha = 0.32;
    drawFacet(ctx, [[0, -8], [-size * 0.32, size * (0.12 + fold * 0.16)], [-size * (0.92 + morph * 0.28) * wingScale, notch]], "#ffffff", "transparent");
    ctx.restore();
  }

  function drawHindWing(ctx, side, fill, foldColour, fold, size, tailScale, morph) {
    ctx.save();
    ctx.scale(side, 1);
    const reach = size * (0.96 + fold * 0.58 + morph * 0.22) * tailScale;
    const drop = size * (0.86 + morph * 0.42) * tailScale;
    const knee = size * (0.34 + fold * 0.18);
    ctx.beginPath();
    ctx.moveTo(-2, 8);
    ctx.lineTo(-reach, knee);
    ctx.lineTo(-size * (0.42 + morph * 0.28) * tailScale, drop);
    ctx.lineTo(0, size * (0.28 + fold * 0.14));
    ctx.closePath();
    ctx.fillStyle = fill;
    ctx.fill();
    ctx.strokeStyle = "rgba(15,23,42,.24)";
    ctx.lineWidth = 1.5;
    ctx.stroke();
    ctx.globalAlpha = 0.26 + fold * 0.26;
    drawFacet(ctx, [[-2, 8], [-size * (0.42 + morph * 0.28) * tailScale, drop], [-reach, knee]], foldColour, "transparent");
    ctx.globalAlpha = 0.26;
    drawFacet(ctx, [[-2, 8], [0, size * (0.28 + fold * 0.14)], [-size * (0.42 + morph * 0.28) * tailScale, drop]], "#ffffff", "transparent");
    ctx.restore();
  }

  function drawFacet(ctx, points, fill, stroke) {
    ctx.beginPath();
    ctx.moveTo(points[0][0], points[0][1]);
    for (let i = 1; i < points.length; i += 1) ctx.lineTo(points[i][0], points[i][1]);
    ctx.closePath();
    ctx.fillStyle = fill;
    ctx.fill();
    if (stroke !== "transparent") {
      ctx.strokeStyle = stroke;
      ctx.lineWidth = 1;
      ctx.stroke();
    }
  }

  function flightProgress(state, flying = true) {
    const now = flying ? Date.now() : (state.pausedAtMs || Date.now());
    const elapsed = now - (state.startedMs || now);
    const duration = Math.max(1, state.durationMs || 4200);
    return clamp((elapsed % (duration * 2)) / duration, 0, 2);
  }

  function flightLeg(state, flying = true) {
    const raw = flightProgress(state, flying);
    const returning = raw >= 1;
    const progress = easeInOut(returning ? raw - 1 : raw);
    return {
      returning,
      progress,
      path: returning
        ? (state.returnPath || reversePath(state.waypoints || [state.from, state.to]))
        : (state.waypoints || [state.from, state.to]),
    };
  }

  function reversePath(points) {
    return Array.isArray(points) ? [...points].reverse() : points;
  }

  function livePalette(palette, t) {
    const next = t < 0.34 ? "#06b6d4" : t < 0.68 ? "#8b5cf6" : "#f97316";
    return {
      forewing: mixHex(palette?.forewing || "#f97316", next, 0.28 + 0.28 * Math.sin(t * Math.PI)),
      hindwing: mixHex(palette?.hindwing || "#facc15", "#22c55e", 0.22 + 0.2 * t),
      fold: mixHex(palette?.fold || "#fb7185", "#38bdf8", 0.25 + 0.35 * Math.sin(t * Math.PI * 2) ** 2),
      body: palette?.body || "#334155",
    };
  }

  function bezierPoint(points, t) {
    const pts = points.length >= 4 ? points : [points[0], points[0], points[1], points[1]];
    const u = 1 - t;
    return {
      x: u ** 3 * pts[0].x + 3 * u * u * t * pts[1].x + 3 * u * t * t * pts[2].x + t ** 3 * pts[3].x,
      y: u ** 3 * pts[0].y + 3 * u * u * t * pts[1].y + 3 * u * t * t * pts[2].y + t ** 3 * pts[3].y,
    };
  }

  function pathAngle(points, t) {
    const a = bezierPoint(points, clamp(t - 0.01, 0, 1));
    const b = bezierPoint(points, clamp(t + 0.01, 0, 1));
    return Math.atan2(b.y - a.y, b.x - a.x);
  }

  function mixHex(a, b, amount) {
    const ca = parseHex(a);
    const cb = parseHex(b);
    const c = ca.map((v, i) => Math.round(v + (cb[i] - v) * clamp(amount, 0, 1)));
    return `rgb(${c[0]}, ${c[1]}, ${c[2]})`;
  }

  function parseHex(hex) {
    const raw = String(hex || "#000000").replace("#", "");
    const full = raw.length === 3 ? raw.split("").map((x) => x + x).join("") : raw.padEnd(6, "0").slice(0, 6);
    return [0, 2, 4].map((i) => parseInt(full.slice(i, i + 2), 16) || 0);
  }

  function easeInOut(t) {
    return t < 0.5 ? 4 * t * t * t : 1 - ((-2 * t + 2) ** 3) / 2;
  }

  function clamp(v, min, max) {
    return Math.min(max, Math.max(min, v));
  }

  function roundRect(ctx, x, y, w, h, r) {
    ctx.beginPath();
    ctx.moveTo(x + r, y);
    ctx.arcTo(x + w, y, x + w, y + h, r);
    ctx.arcTo(x + w, y + h, x, y + h, r);
    ctx.arcTo(x, y + h, x, y, r);
    ctx.arcTo(x, y, x + w, y, r);
    ctx.closePath();
  }

  document.addEventListener("DOMContentLoaded", registerIMUIModules);

  // ── Visual helpers ────────────────────────────────────────────────────────
  function setSseStatus(connected) {
    const el = document.getElementById("sse-status");
    const txt = document.getElementById("sse-status-text");
    if (!el || !txt) return;
    el.className = `sse-status ${connected ? "connected" : "disconnected"}`;
    txt.textContent = connected ? "SSE live" : "SSE disconnected";
  }

  function flashStoreRow(key) {
    // The store-refresh swap lands shortly after; wait for it to settle.
    setTimeout(() => {
      const row = document.querySelector(`[data-store-key="${CSS.escape(key)}"]`);
      if (!row) return;
      row.classList.remove("store-row-flash");
      void row.offsetWidth; // restart the animation if mid-flight
      row.classList.add("store-row-flash");
    }, 120);
  }

  const FROM_CLASS = {
    elm: "log-from-elm",
    htmx: "log-from-htmx",
    sse: "log-from-sse",
    go: "log-from-go",
    datastar: "log-from-datastar",
    broker: "log-from-sse",
    imui: "log-from-imui",
  };

  function log(from, to, description) {
    const container = document.getElementById("activity-entries");
    if (!container) return;
    const placeholder = container.querySelector(".log-entry:only-child");
    if (placeholder && placeholder.querySelector(".log-time")?.textContent === "--:--:--") {
      placeholder.remove();
    }
    const now = new Date();
    const time = [now.getHours(), now.getMinutes(), now.getSeconds()]
      .map((n) => String(n).padStart(2, "0"))
      .join(":");
    const entry = document.createElement("div");
    entry.className = "log-entry";
    entry.innerHTML =
      `<span class="log-time">${time}</span>` +
      `<span class="log-msg"><span class="${FROM_CLASS[from] || ""}">[${from}→${to}]</span> ${description}</span>`;
    container.prepend(entry);
    while (container.children.length > 50) container.removeChild(container.lastChild);
  }
})();
