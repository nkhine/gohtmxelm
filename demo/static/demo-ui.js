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
  let invadersFragmentKey = "";
  let gridWarsFragmentKey = "";
  let canyonFragmentKey = "";

  // ── Route Elm state writes to the right endpoint ──────────────────────────
  // The host maps shared-state keys to server endpoints. "statementRange" is a
  // range-picker command (a JSON string), not a KV write.
  document.addEventListener("gohtmxelm:state-set", (e) => {
    const { key, value, source } = e.detail;
    if (key === "statementRange") return postRange(value);
    if (key === "latticeCommand") return postLatticeCommand(value, source);
    if (key === "butterflyCommand") return postButterflyCommand(value, source);
    if (key === "invadersCommand") return postInvadersCommand(value, source);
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

  function postInvadersCommand(value, source) {
    let command;
    try {
      command = typeof value === "string" ? JSON.parse(value) : value;
    } catch (err) {
      return console.warn("invalid invadersCommand payload", value, err);
    }
    command.source = "elm";
    log("elm", "go", `invaders ${command.action || "command"} from ${source}`);
    fetch("/api/invaders/command", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ command }),
    }).catch((err) => console.warn("invaders command failed", err));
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
    if (event === "invaders-state") return applyInvaders(data);
    if (event === "gridwars-state") return applyGridWars(data);
    if (event === "canyon-state") return applyCanyon(data);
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

  function applyInvaders(data) {
    if (!data || typeof data !== "object") return;
    const key = [data.status, data.player, data.score, data.lives, data.wave, data.weaponName, data.charges, data.nukes, data.accuracy, data.destroyed, data.lastAction, data.lastSource].join("|");
    if (key !== invadersFragmentKey) {
      invadersFragmentKey = key;
      log("sse", "htmx", `INVADERS seq=${data.seq} score=${data.score || 0} lives=${data.lives ?? "?"}`);
      if (window.htmx) window.htmx.trigger(document.body, "invaders-change");
    }
  }

  function applyGridWars(data) {
    if (!data || typeof data !== "object") return;
    const key = [data.status, data.score, data.lives, data.wave, data.enemies?.length, data.lastAction].join("|");
    if (key !== gridWarsFragmentKey) {
      gridWarsFragmentKey = key;
      log("sse", "htmx", `GRIDWARS seq=${data.seq} score=${data.score || 0}`);
      if (window.htmx) window.htmx.trigger(document.body, "gridwars-change");
    }
  }

  function applyCanyon(data) {
    if (!data || typeof data !== "object") return;
    const key = [data.status, data.map, data.difficulty, data.coins, data.lives, data.wave, data.selected, data.lastAction].join("|");
    if (key !== canyonFragmentKey) {
      canyonFragmentKey = key;
      log("sse", "htmx", `CANYON seq=${data.seq} wave=${data.wave || 0}`);
      if (window.htmx) window.htmx.trigger(document.body, "canyon-change");
    }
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
      return;
    }

    if (e.target.closest(".invaders-controls button")) {
      setTimeout(() => document.getElementById("invaders-canvas")?.focus(), 0);
    }

    const canyonMode = e.target.closest("[data-canyon-mode]");
    if (canyonMode) {
      e.preventDefault();
      window.canyonMode = canyonMode.dataset.canyonMode || "place";
      document.querySelectorAll("[data-canyon-mode]").forEach((button) => {
        button.classList.toggle("active", button === canyonMode);
      });
      setTimeout(() => document.getElementById("canyon-canvas")?.focus(), 0);
      return;
    }

    const sound = e.target.closest("[data-invaders-sound]");
    if (sound) {
      e.preventDefault();
      const muted = toggleInvadersSound();
      const label = sound.querySelector("span:not(.cassette-icon)");
      if (label) label.textContent = muted ? "Muted" : "Sound";
      document.getElementById("invaders-canvas")?.focus();
    }
  });

  document.addEventListener("pointerdown", (e) => {
    const touch = e.target.closest("[data-invaders-touch]");
    if (!touch) return;
    e.preventDefault();
    const action = touch.dataset.invadersTouch;
    if (action === "left" || action === "right") sendInvadersAction("move", { dir: action, source: "touch" });
    if (action === "fire") sendInvadersAction("fire", { source: "touch" });
    document.getElementById("invaders-canvas")?.focus();
  });

  document.addEventListener("pointerup", (e) => {
    const touch = e.target.closest("[data-invaders-touch]");
    if (!touch) return;
    e.preventDefault();
    if (touch.dataset.invadersTouch === "left" || touch.dataset.invadersTouch === "right") {
      sendInvadersAction("stop", { source: "touch" });
    }
    document.getElementById("invaders-canvas")?.focus();
  });

  function sendInvadersAction(action, extra = {}) {
    fetch("/api/invaders/command", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ command: { action, ...extra } }),
    }).catch((err) => console.warn("invaders action failed", err));
  }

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
    window.GoHTMXElmIMUI.register("ArcadeInvaders", {
      init() {
        return {
          state: null,
          keys: new Set(),
          lastMove: "",
          lastFire: 0,
          explosionSeq: 0,
          explosion: [],
          lastSeq: 0,
          shakeUntil: 0,
          waveUntil: 0,
          waveText: "",
          leaderboardTab: "all",
        };
      },
      event(model, event, api) {
        if (event.name !== "invaders-state") return;
        const next = event.data;
        reactToInvadersEvents(model, next);
        if (next?.status === "game-over" && next?.lastAction === "ship hit" && model.explosionSeq !== next.seq) {
          model.explosionSeq = next.seq;
          model.explosion = makeShipExplosion(next.shipX || 0.5, 0.88, next.seq || 1);
        }
        model.state = event.data;
        api.invalidate();
      },
      input(model, input, api) {
        if (input.type === "pointerup") {
          api.canvas.focus();
          if (model.state?.status === "game-over") {
            const action = invadersGameOverActionAt(input.position, api.canvas);
            if (["all", "daily", "weekly"].includes(action)) {
              model.leaderboardTab = action;
              api.invalidate();
              return;
            }
            if (action === "start") {
              const name = document.getElementById("invaders-player")?.value || model.state.player || "";
              api.command({ action: "start", source: "imui", name });
              return;
            }
            if (action === "exit") {
              api.command({ action: "reset", source: "imui" });
              return;
            }
          }
          if (!model.state || model.state.status !== "playing") {
            const name = document.getElementById("invaders-player")?.value || "";
            api.command({ action: "start", source: "imui", name });
          } else {
            fireInvaderLaser(model, api);
          }
        }
        if (input.type === "keydown") {
          const key = input.key || "";
          const keys = invadersKeys();
          if (isInvadersControlKey(key, keys)) {
            input.preventDefault?.();
          }
          if (key === "Enter") {
            const name = document.getElementById("invaders-player")?.value || "";
            api.command({ action: "start", source: "imui", name });
          }
          if (key === "p" || key === "P") {
            if (!model.state || ["ready", "name-required", "game-over"].includes(model.state.status)) {
              const name = document.getElementById("invaders-player")?.value || model.state?.player || "";
              api.command({ action: "start", source: "imui", name });
            } else {
              api.command({ action: "toggle", source: "imui" });
            }
          }
          if (key === "r" || key === "R") api.command({ action: "reset", source: "imui" });
          if (key === "m" || key === "M") {
            const muted = toggleInvadersSound();
            const button = document.querySelector("[data-invaders-sound] span:not(.cassette-icon)");
            if (button) button.textContent = muted ? "Muted" : "Sound";
          }
          if (keyMatches(key, keys.fire)) fireInvaderLaser(model, api);
          if (keyMatches(key, keys.charge)) api.command({ action: "charge", source: "imui" });
          if (keyMatches(key, keys.nuke)) api.command({ action: "nuke", source: "imui" });
          if (keyMatches(key, keys.left)) {
            model.keys.add("left");
            setInvaderMove(model, api);
          }
          if (keyMatches(key, keys.right)) {
            model.keys.add("right");
            setInvaderMove(model, api);
          }
        }
        if (input.type === "keyup") {
          const key = input.key || "";
          const keys = invadersKeys();
          if (keyMatches(key, keys.left)) {
            model.keys.delete("left");
            setInvaderMove(model, api);
          }
          if (keyMatches(key, keys.right)) {
            model.keys.delete("right");
            setInvaderMove(model, api);
          }
        }
      },
      draw(model, api) {
        drawInvaders(model, api);
        if (model.state?.status === "playing" || model.explosion?.length) api.invalidate();
      },
    });
    window.GoHTMXElmIMUI.register("GridWars", {
      init() {
        return { state: null, keys: new Set(), lastMove: "", aim: { x: 1, y: 0 } };
      },
      event(model, event, api) {
        if (event.name !== "gridwars-state") return;
        model.state = event.data;
        api.invalidate();
      },
      input(model, input, api) {
        if (input.type === "pointermove") {
          const rect = api.canvas.getBoundingClientRect();
          model.aim = { x: input.position.x / rect.width, y: input.position.y / rect.height };
        }
        if (input.type === "pointerup") {
          api.canvas.focus();
          if (!model.state || model.state.status !== "playing") api.command({ action: "start", source: "imui" });
          else api.command({ action: "fire", source: "imui", x: model.aim.x, y: model.aim.y });
        }
        if (input.type === "keydown") {
          const key = input.key || "";
          if (["ArrowLeft", "ArrowRight", "ArrowUp", "ArrowDown", "a", "A", "d", "D", "w", "W", "s", "S", " "].includes(key)) input.preventDefault?.();
          if (key === "Enter" || key === "p" || key === "P") api.command({ action: "toggle", source: "imui" });
          if (key === " " || key === "f" || key === "F") api.command({ action: "fire", source: "imui", x: model.aim.x, y: model.aim.y });
          if (key === "ArrowLeft" || key === "a" || key === "A") model.keys.add("left");
          if (key === "ArrowRight" || key === "d" || key === "D") model.keys.add("right");
          if (key === "ArrowUp" || key === "w" || key === "W") model.keys.add("up");
          if (key === "ArrowDown" || key === "s" || key === "S") model.keys.add("down");
          setGridWarsMove(model, api);
        }
        if (input.type === "keyup") {
          const key = input.key || "";
          if (key === "ArrowLeft" || key === "a" || key === "A") model.keys.delete("left");
          if (key === "ArrowRight" || key === "d" || key === "D") model.keys.delete("right");
          if (key === "ArrowUp" || key === "w" || key === "W") model.keys.delete("up");
          if (key === "ArrowDown" || key === "s" || key === "S") model.keys.delete("down");
          setGridWarsMove(model, api);
        }
      },
      draw(model, api) {
        drawGridWars(model, api);
        if (model.state?.status === "playing") api.invalidate();
      },
    });
    window.GoHTMXElmIMUI.register("CanyonDefense", {
      init() {
        window.canyonMode = window.canyonMode || "place";
        return { state: null, mode: window.canyonMode, hover: null, movingTower: null };
      },
      event(model, event, api) {
        if (event.name !== "canyon-state") return;
        model.state = event.data;
        api.invalidate();
      },
      input(model, input, api) {
        if (input.type === "pointermove") {
          const rect = api.canvas.getBoundingClientRect();
          model.hover = { x: input.position.x / rect.width, y: input.position.y / rect.height };
          api.invalidate();
        }
        if (input.type === "pointerdown") {
          api.canvas.focus();
          model.mode = window.canyonMode || model.mode || "place";
          const rect = api.canvas.getBoundingClientRect();
          const x = input.position.x / rect.width;
          const y = input.position.y / rect.height;
          model.movingTower = model.mode === "move" ? canyonTowerAt(model.state, x, y) : null;
          api.invalidate();
        }
        if (input.type === "pointerup") {
          api.canvas.focus();
          const rect = api.canvas.getBoundingClientRect();
          const x = input.position.x / rect.width;
          const y = input.position.y / rect.height;
          model.mode = window.canyonMode || model.mode || "place";
          if (model.mode === "move") {
            const tower = model.movingTower || canyonTowerAt(model.state, x, y);
            if (tower) api.command({ action: "move", source: "imui", towerId: tower.id, fromX: tower.x, fromY: tower.y, x, y });
            model.movingTower = null;
          } else {
            api.command({ action: model.mode, source: "imui", x, y });
          }
        }
        if (input.type === "keydown") {
          const key = input.key || "";
          if ([" ", "u", "U", "x", "X", "m", "M", "b", "B", "p", "P", "1", "2", "3"].includes(key)) input.preventDefault?.();
          if (key === " " || key === "p" || key === "P") api.command({ action: "toggle", source: "imui" });
          if (key === "u" || key === "U") window.canyonMode = model.mode = "upgrade";
          if (key === "x" || key === "X") window.canyonMode = model.mode = "sell";
          if (key === "m" || key === "M") window.canyonMode = model.mode = "move";
          if (key === "b" || key === "B") window.canyonMode = model.mode = "place";
          if (key === "1") api.command({ action: "select", source: "imui", tower: "missile" });
          if (key === "2") api.command({ action: "select", source: "imui", tower: "aa" });
          if (key === "3") api.command({ action: "select", source: "imui", tower: "silo" });
          api.invalidate();
        }
      },
      draw(model, api) {
        drawCanyonDefense(model, api);
        if (model.state?.status === "running") api.invalidate();
      },
    });
  }

  function setGridWarsMove(model, api) {
    const x = model.keys.has("left") && !model.keys.has("right") ? "left" : model.keys.has("right") && !model.keys.has("left") ? "right" : "";
    const y = model.keys.has("up") && !model.keys.has("down") ? "up" : model.keys.has("down") && !model.keys.has("up") ? "down" : "";
    const dir = x || y;
    if (dir === model.lastMove) return;
    model.lastMove = dir;
    api.command(dir ? { action: "move", source: "imui", dir } : { action: "stop", source: "imui" });
  }

  function setInvaderMove(model, api) {
    const dir = model.keys.has("left") && !model.keys.has("right")
      ? "left"
      : model.keys.has("right") && !model.keys.has("left")
        ? "right"
        : "";
    if (dir === model.lastMove) return;
    model.lastMove = dir;
    api.command(dir ? { action: "move", source: "imui", dir } : { action: "stop", source: "imui" });
  }

  function reactToInvadersEvents(model, next) {
    if (!next || next.seq === model.lastSeq) return;
    const action = next.lastAction || "";
    if (action.includes("ship hit")) {
      model.shakeUntil = performance.now() + 420;
      playInvadersSound("hit");
    } else if (action.includes("destroyed") || action.includes("detonated") || action.includes("nuclear")) {
      playInvadersSound("boom");
    } else if (action.includes("laser fired")) {
      playInvadersSound("laser");
    } else if (action.includes("charge launched")) {
      playInvadersSound("charge");
    } else if (action.includes("bonus ufo")) {
      playInvadersSound("ufo");
    }
    if (action.includes("wave") && action.includes("incoming")) {
      model.waveUntil = performance.now() + 1600;
      model.waveText = String(action).toUpperCase();
      playInvadersSound("wave");
    }
    if (next.status === "playing" && model.state?.status !== "playing") {
      playInvadersSound("start");
    }
    model.lastSeq = next.seq;
  }

  function fireInvaderLaser(model, api) {
    const now = performance.now();
    if (now - model.lastFire < 180) return;
    model.lastFire = now;
    api.command({ action: "fire", source: "imui" });
  }

  function drawInvaders(model, api) {
    const { ctx, canvas, dpr } = api;
    const w = canvas.width / dpr;
    const h = canvas.height / dpr;
    ctx.clearRect(0, 0, w, h);
    ctx.fillStyle = "#000";
    ctx.fillRect(0, 0, w, h);
    drawStarNoise(ctx, w, h);

    const state = model.state;
    ctx.save();
    ctx.textBaseline = "top";
    ctx.font = `${Math.max(12, Math.floor(w / 58))}px Menlo, Consolas, monospace`;
    ctx.fillStyle = "#fef08a";
    ctx.fillText(`SCORE ${padScore(state?.score || 0)}`, 18, 14);
    ctx.textAlign = "center";
    ctx.fillText(`WAVE ${state?.wave || 1}`, w / 2, 14);
    ctx.textAlign = "right";
    ctx.fillText(`LIVES ${state?.lives ?? 3}`, w - 18, 14);
    ctx.restore();

    if (!state) {
      drawInvadersOverlay(ctx, w, h, "WAITING FOR INVADERS-STATE", "OPENING SSE STREAM");
      drawScanlines(ctx, w, h);
      return;
    }

    ctx.save();
    const shake = invadersShake(model);
    ctx.translate(shake.x, shake.y);
    for (const inv of state.invaders || []) {
      if (!inv.alive) continue;
      drawPixelInvader(ctx, inv.x * w, inv.y * h, Math.max(2.2, w / 260), inv.kind || 1, state.invaderPhase || 0, inv.health || 3);
    }
    for (const exp of state.explosions || []) {
      drawInvaderExplosion(ctx, exp, w, h, Math.max(2.2, w / 260));
    }
    for (const popup of state.scorePopups || []) {
      drawScorePopup(ctx, popup, w, h);
    }
    if (state.ufo && state.ufo.alive) {
      drawBonusUFO(ctx, state.ufo.x * w, state.ufo.y * h, Math.max(2.4, w / 245));
    }
    for (const b of state.shields || []) {
      if ((b.health || 0) <= 0) continue;
      const alpha = 0.28 + (b.health / 3) * 0.72;
      ctx.fillStyle = `rgba(125, 252, 143, ${alpha})`;
      ctx.fillRect(b.x * w - w * 0.009, b.y * h - h * 0.008, w * 0.018, h * 0.016);
    }
    for (const flash of state.shieldFlashes || []) drawShieldFlash(ctx, flash, w, h);
    for (const blast of state.nukeBlasts || []) drawNukeBlast(ctx, blast, w, h);
    for (const shot of state.playerShots || []) drawLaser(ctx, shot.x * w, shot.y * h, -1, shotColour(shot), shot);
    for (const shot of state.enemyShots || []) drawLaser(ctx, shot.x * w, shot.y * h, 1, "#fb7185", shot);
    if (state.status === "game-over" && state.lastAction === "ship hit") {
      drawShipExplosion(ctx, model, w, h, Math.max(2.4, w / 240));
    } else {
      drawPlayerCannon(ctx, state.shipX * w, h * 0.88, Math.max(2.4, w / 240), state.lives);
    }
    ctx.restore();

    drawInvadersHudExtras(ctx, w, h, state);
    if (model.waveUntil > performance.now()) drawWaveBanner(ctx, w, h, model.waveText);

    const status = state.status || "ready";
    if (status === "ready" || status === "name-required") {
      drawAttractMode(ctx, w, h, state);
    } else if (status === "paused") {
      drawInvadersOverlay(ctx, w, h, "PAUSED", "P OR BUTTON TO RESUME");
    } else if (status === "game-over") {
      drawInvadersGameOver(ctx, w, h, state, model.leaderboardTab);
    }

    ctx.save();
    ctx.textAlign = "left";
    ctx.textBaseline = "bottom";
    ctx.font = `${Math.max(10, Math.floor(w / 76))}px Menlo, Consolas, monospace`;
    ctx.fillStyle = "#86efac";
    const keys = invadersKeys();
    ctx.fillText(`${keyLabel(keys.left)}/${keyLabel(keys.right)} MOVE  ${keyLabel(keys.fire)} FIRE  ${keyLabel(keys.charge)} CHARGE (${state.charges || 0})  ${keyLabel(keys.nuke)} NUKE (${state.nukes || 0})  P PAUSE`, 18, h - 14);
    ctx.restore();
    drawScanlines(ctx, w, h);
  }

  function invaderSprite(kind) {
    const frames = {
      1: [
        "00111100",
        "11111111",
        "11011011",
        "11111111",
        "00100100",
        "01000010",
      ],
      2: [
        "01000010",
        "00100100",
        "01111110",
        "11011011",
        "11111111",
        "10100101",
      ],
      3: [
        "00011000",
        "00111100",
        "01111110",
        "11011011",
        "01111110",
        "01000010",
      ],
    };
    return frames[kind] || frames[1];
  }

  function drawPixelInvader(ctx, x, y, unit, kind, phase, health) {
    const sprite = invaderSprite(kind);
    const wiggle = phase % 16 < 8 ? 1 : -1;
    ctx.fillStyle = invaderColour(kind, health);
    const rows = sprite.length;
    const cols = sprite[0].length;
    const left = x - (cols * unit) / 2 + wiggle;
    const top = y - (rows * unit) / 2;
    for (let row = 0; row < rows; row += 1) {
      for (let col = 0; col < cols; col += 1) {
        if (sprite[row][col] === "1") ctx.fillRect(left + col * unit, top + row * unit, unit, unit);
      }
    }
  }

  function invaderColour(kind, health) {
    if (health <= 1) return "#ef4444";
    if (health === 2) return "#fb923c";
    return kind === 3 ? "#fef08a" : kind === 2 ? "#7dfc8f" : "#67e8f9";
  }

  function drawInvaderExplosion(ctx, exp, w, h, unit) {
    const sprite = invaderSprite(exp.kind || 1);
    const age = Math.max(0, exp.age || 0);
    const life = 0.85;
    const alpha = clamp(1 - age / life, 0, 1);
    const seed = hashString(exp.id || `${exp.x}:${exp.y}:${exp.kind}`);
    let n = seed >>> 0;
    const rnd = () => {
      n = (1664525 * n + 1013904223) >>> 0;
      return n / 4294967296;
    };
    const rows = sprite.length;
    const cols = sprite[0].length;
    const cx = (exp.x || 0) * w;
    const cy = (exp.y || 0) * h;
    ctx.save();
    ctx.globalAlpha = alpha;
    for (let row = 0; row < rows; row += 1) {
      for (let col = 0; col < cols; col += 1) {
        if (sprite[row][col] !== "1") continue;
        const angle = rnd() * Math.PI * 2;
        const speed = 34 + rnd() * 74;
        const spin = (rnd() - 0.5) * 10;
        const ox = (col - cols / 2) * unit;
        const oy = (row - rows / 2) * unit;
        const x = cx + ox + Math.cos(angle) * speed * age;
        const y = cy + oy + Math.sin(angle) * speed * age + 28 * age * age;
        ctx.save();
        ctx.translate(x, y);
        ctx.rotate(spin * age);
        ctx.fillStyle = rnd() > 0.42 ? "#fef08a" : "#ef4444";
        ctx.fillRect(-unit / 2, -unit / 2, unit, unit);
        ctx.restore();
      }
    }
    ctx.restore();
  }

  function drawScorePopup(ctx, popup, w, h) {
    const age = Math.max(0, popup.age || 0);
    const alpha = clamp(1 - age / 0.9, 0, 1);
    ctx.save();
    ctx.globalAlpha = alpha;
    ctx.textAlign = "center";
    ctx.textBaseline = "middle";
    ctx.font = `${Math.max(10, Math.floor(w / 64))}px Menlo, Consolas, monospace`;
    ctx.fillStyle = "#fef08a";
    ctx.fillText(`+${popup.value || 0}`, (popup.x || 0) * w, (popup.y || 0) * h - age * 34);
    ctx.restore();
  }

  function drawShieldFlash(ctx, flash, w, h) {
    const age = Math.max(0, flash.age || 0);
    const alpha = clamp(1 - age / 0.36, 0, 1);
    ctx.save();
    ctx.globalAlpha = alpha;
    ctx.strokeStyle = "#fef08a";
    ctx.lineWidth = 2;
    ctx.strokeRect((flash.x || 0) * w - w * 0.013, (flash.y || 0) * h - h * 0.012, w * 0.026, h * 0.024);
    ctx.restore();
  }

  function drawNukeBlast(ctx, blast, w, h) {
    const age = Math.max(0, blast.age || 0);
    const t = clamp(age / 1.25, 0, 1);
    ctx.save();
    ctx.globalAlpha = 1 - t;
    ctx.strokeStyle = "#fef08a";
    ctx.lineWidth = 4;
    ctx.beginPath();
    ctx.arc((blast.x || 0.5) * w, (blast.y || 0.5) * h, t * Math.max(w, h) * 0.72, 0, Math.PI * 2);
    ctx.stroke();
    ctx.globalAlpha = (1 - t) * 0.22;
    ctx.fillStyle = "#ef4444";
    ctx.fillRect(0, 0, w, h);
    ctx.restore();
  }

  function drawInvadersHudExtras(ctx, w, h, state) {
    ctx.save();
    ctx.textBaseline = "top";
    ctx.font = `${Math.max(10, Math.floor(w / 70))}px Menlo, Consolas, monospace`;
    ctx.fillStyle = state.charges > 0 ? "#67e8f9" : "#475569";
    ctx.fillText(`C:${state.charges || 0}`, 18, 36);
    ctx.fillStyle = state.nukes > 0 ? "#fb7185" : "#475569";
    ctx.fillText(`N:${state.nukes || 0}`, 68, 36);
    ctx.textAlign = "right";
    ctx.fillStyle = "#86efac";
    ctx.fillText(`ACC ${state.accuracy || 0}%`, w - 18, 36);
    ctx.restore();
  }

  function drawGridWars(model, api) {
    const { ctx, canvas, dpr } = api;
    const w = canvas.width / dpr;
    const h = canvas.height / dpr;
    const state = model.state;
    ctx.clearRect(0, 0, w, h);
    ctx.fillStyle = "#030712";
    ctx.fillRect(0, 0, w, h);

    ctx.save();
    ctx.strokeStyle = "rgba(34, 211, 238, .16)";
    ctx.lineWidth = 1;
    const step = Math.max(24, Math.floor(w / 24));
    for (let x = 0; x <= w; x += step) {
      ctx.beginPath();
      ctx.moveTo(x, 0);
      ctx.lineTo(x, h);
      ctx.stroke();
    }
    for (let y = 0; y <= h; y += step) {
      ctx.beginPath();
      ctx.moveTo(0, y);
      ctx.lineTo(w, y);
      ctx.stroke();
    }
    ctx.restore();

    ctx.save();
    ctx.textBaseline = "top";
    ctx.font = `${Math.max(12, Math.floor(w / 58))}px Menlo, Consolas, monospace`;
    ctx.fillStyle = "#67e8f9";
    ctx.fillText(`SCORE ${padScore(state?.score || 0)}`, 18, 14);
    ctx.textAlign = "center";
    ctx.fillText(`WAVE ${state?.wave || 1}`, w / 2, 14);
    ctx.textAlign = "right";
    ctx.fillText(`LIVES ${state?.lives ?? 3}`, w - 18, 14);
    ctx.restore();

    if (!state) {
      drawInvadersOverlay(ctx, w, h, "WAITING FOR GRIDWARS", "OPENING SSE STREAM");
      drawScanlines(ctx, w, h);
      return;
    }

    for (const spark of state.sparks || []) {
      const age = clamp(spark.age || 0, 0, 1);
      ctx.save();
      ctx.globalAlpha = 1 - age;
      ctx.strokeStyle = spark.colour || "#fef08a";
      ctx.lineWidth = 2;
      ctx.beginPath();
      ctx.arc((spark.x || 0) * w, (spark.y || 0) * h, 8 + age * 26, 0, Math.PI * 2);
      ctx.stroke();
      ctx.restore();
    }

    for (const bullet of state.bullets || []) {
      ctx.save();
      ctx.strokeStyle = "#fef08a";
      ctx.lineWidth = 3;
      ctx.beginPath();
      const x = (bullet.x || 0) * w;
      const y = (bullet.y || 0) * h;
      ctx.moveTo(x, y);
      ctx.lineTo(x - (bullet.vx || 0) * w * 0.025, y - (bullet.vy || 0) * h * 0.025);
      ctx.stroke();
      ctx.restore();
    }

    for (const enemy of state.enemies || []) {
      const x = (enemy.x || 0) * w;
      const y = (enemy.y || 0) * h;
      const r = Math.max(9, w * 0.015) * (enemy.kind === "brute" ? 1.35 : enemy.kind === "runner" ? 0.85 : 1);
      ctx.save();
      ctx.translate(x, y);
      ctx.rotate((performance.now() / 750) + (enemy.x || 0) * 4);
      ctx.strokeStyle = enemy.kind === "brute" ? "#fb7185" : enemy.kind === "runner" ? "#a3e635" : "#c084fc";
      ctx.fillStyle = "rgba(15, 23, 42, .86)";
      ctx.lineWidth = 2;
      ctx.beginPath();
      for (let i = 0; i < 6; i += 1) {
        const a = (Math.PI * 2 * i) / 6;
        const px = Math.cos(a) * r;
        const py = Math.sin(a) * r;
        if (i === 0) ctx.moveTo(px, py);
        else ctx.lineTo(px, py);
      }
      ctx.closePath();
      ctx.fill();
      ctx.stroke();
      ctx.rotate(-performance.now() / 420);
      ctx.fillStyle = ctx.strokeStyle;
      ctx.fillRect(-r * 0.28, -r * 0.28, r * 0.56, r * 0.56);
      ctx.restore();
    }

    const px = (state.playerX || 0.5) * w;
    const py = (state.playerY || 0.5) * h;
    const aimX = (model.aim?.x ?? 0.5) * w;
    const aimY = (model.aim?.y ?? 0.5) * h;
    const angle = Math.atan2(aimY - py, aimX - px);
    ctx.save();
    ctx.translate(px, py);
    ctx.rotate(angle);
    ctx.fillStyle = "#67e8f9";
    ctx.strokeStyle = "#fef08a";
    ctx.lineWidth = 2;
    ctx.beginPath();
    ctx.moveTo(18, 0);
    ctx.lineTo(-13, -11);
    ctx.lineTo(-7, 0);
    ctx.lineTo(-13, 11);
    ctx.closePath();
    ctx.fill();
    ctx.stroke();
    ctx.restore();

    ctx.save();
    ctx.textAlign = "left";
    ctx.textBaseline = "bottom";
    ctx.font = `${Math.max(10, Math.floor(w / 72))}px Menlo, Consolas, monospace`;
    ctx.fillStyle = "#93c5fd";
    ctx.fillText("WASD/ARROWS MOVE  SPACE FIRE  P PAUSE", 18, h - 14);
    ctx.restore();

    if (state.status === "ready") drawInvadersOverlay(ctx, w, h, "GRID WARS", "CLICK OR ENTER TO START");
    if (state.status === "paused") drawInvadersOverlay(ctx, w, h, "PAUSED", "P TO RESUME");
    if (state.status === "game-over") drawInvadersOverlay(ctx, w, h, "GAME OVER", `SCORE ${padScore(state.score || 0)}`);
    drawScanlines(ctx, w, h);
  }

  function drawCanyonDefense(model, api) {
    const { ctx, canvas, dpr } = api;
    const size = canvasCSSSize(canvas, dpr);
    const w = size.width;
    const h = size.height;
    const state = model.state;
    const sx = canvas.width / Math.max(1, w);
    const sy = canvas.height / Math.max(1, h);
    ctx.setTransform(sx, 0, 0, sy, 0, 0);
    ctx.clearRect(0, 0, w, h);
    const bg = ctx.createLinearGradient(0, 0, 0, h);
    bg.addColorStop(0, "#1c1917");
    bg.addColorStop(0.48, "#3f2f1f");
    bg.addColorStop(1, "#111827");
    ctx.fillStyle = bg;
    ctx.fillRect(0, 0, w, h);

    drawCanyonBackdrop(ctx, w, h);
    if (!state) {
      drawInvadersOverlay(ctx, w, h, "WAITING FOR CANYON", "OPENING SSE STREAM");
      drawScanlines(ctx, w, h);
      return;
    }

    const path = state.path || [];
    ctx.save();
    ctx.lineCap = "round";
    ctx.lineJoin = "round";
    ctx.strokeStyle = "#7c2d12";
    ctx.lineWidth = Math.max(34, w * 0.07);
    drawPolyline(ctx, path, w, h);
    ctx.stroke();
    ctx.strokeStyle = "#a16207";
    ctx.lineWidth = Math.max(24, w * 0.052);
    drawPolyline(ctx, path, w, h);
    ctx.stroke();
    ctx.setLineDash([10, 12]);
    ctx.strokeStyle = "rgba(254, 240, 138, .42)";
    ctx.lineWidth = 2;
    drawPolyline(ctx, path, w, h);
    ctx.stroke();
    ctx.restore();

    if (model.hover) {
      const ok = canyonBuildable(path, model.hover.x, model.hover.y);
      ctx.save();
      ctx.globalAlpha = 0.82;
      ctx.fillStyle = ok ? "rgba(132, 204, 22, .18)" : "rgba(239, 68, 68, .18)";
      ctx.strokeStyle = ok ? "#a3e635" : "#ef4444";
      ctx.lineWidth = 2;
      ctx.beginPath();
      ctx.arc(model.hover.x * w, model.hover.y * h, Math.max(18, w * 0.026), 0, Math.PI * 2);
      ctx.fill();
      ctx.stroke();
      ctx.restore();
    }

    for (const tower of state.towers || []) {
      const x = (tower.x || 0) * w;
      const y = (tower.y || 0) * h;
      const range = (tower.range || 0.16) * Math.min(w, h);
      ctx.save();
      ctx.globalAlpha = 0.12;
      ctx.fillStyle = tower.kind === "silo" ? "#fb7185" : tower.kind === "aa" ? "#67e8f9" : "#fef08a";
      ctx.beginPath();
      ctx.arc(x, y, range, 0, Math.PI * 2);
      ctx.fill();
      ctx.globalAlpha = 1;
      drawCanyonTowerShape(ctx, tower.kind, x, y, Math.max(0.82, w / 740), canyonAimAngle(tower, state, path));
      ctx.fillStyle = "#bbf7d0";
      ctx.font = "11px Menlo, Consolas, monospace";
      ctx.textAlign = "center";
      ctx.fillText(String(tower.level || 1), x, y + 28);
      ctx.restore();
    }

    for (const shot of state.shots || []) {
      ctx.save();
      ctx.strokeStyle = shot.kind === "silo" ? "#fb7185" : shot.kind === "aa" ? "#67e8f9" : "#fef08a";
      ctx.lineWidth = shot.kind === "silo" ? 4 : 2;
      ctx.beginPath();
      ctx.moveTo((shot.x2 || shot.x || 0) * w, (shot.y2 || shot.y || 0) * h);
      ctx.lineTo((shot.tx || 0) * w, (shot.ty || 0) * h);
      ctx.stroke();
      ctx.restore();
    }

    for (const enemy of state.enemies || []) {
      const x = (enemy.x || 0) * w;
      const y = (enemy.y || 0) * h;
      const r = enemy.kind === "drone" ? 14 : enemy.kind === "tank" ? 17 : 14;
      drawCanyonEnemyShape(ctx, enemy.kind, x, y, Math.max(0.86, w / 740), enemy.progress || 0);
      const hp = clamp((enemy.health || 1) / Math.max(1, enemy.maxHealth || enemy.health || 1), 0, 1);
      ctx.fillStyle = "#450a0a";
      ctx.fillRect(x - 16, y - r - 10, 32, 4);
      ctx.fillStyle = hp > 0.55 ? "#84cc16" : hp > 0.25 ? "#facc15" : "#ef4444";
      ctx.fillRect(x - 16, y - r - 10, 32 * hp, 4);
    }

    ctx.save();
    ctx.textBaseline = "top";
    ctx.font = `${Math.max(12, Math.floor(w / 58))}px Menlo, Consolas, monospace`;
    ctx.fillStyle = "#fef08a";
    ctx.fillText(`COINS ${state.coins || 0}`, 18, 14);
    ctx.textAlign = "center";
    ctx.fillText(`WAVE ${state.wave || 0}/${state.maxWaves || 30}`, w / 2, 14);
    ctx.textAlign = "right";
    ctx.fillText(`BASE ${state.lives ?? 20}`, w - 18, 14);
    ctx.restore();

    const status = state.status || "planning";
    if (status === "planning") drawCanyonStatusPill(ctx, w, "CANYON DEFENSE", "PLACE TOWERS");
    if (status === "paused") drawCanyonStatusPill(ctx, w, "PAUSED", "SPACE OR P");
    if (status === "game-over") drawInvadersOverlay(ctx, w, h, "TOWN OVERRUN", `WAVE ${state.wave || 0}`);
    if (status === "victory") drawInvadersOverlay(ctx, w, h, "CANYON HELD", `WAVES ${state.maxWaves || state.wave || 0}`);

    ctx.save();
    ctx.textAlign = "left";
    ctx.textBaseline = "bottom";
    ctx.font = `${Math.max(10, Math.floor(w / 72))}px Menlo, Consolas, monospace`;
    ctx.fillStyle = "#fde68a";
    ctx.fillText("CLICK PLACE  M MOVE  1 MISSILE  2 AA  3 SILO  U UPGRADE  X SELL  SPACE PLAY", 18, h - 14);
    ctx.restore();
    drawScanlines(ctx, w, h);
  }

  function drawCanyonStatusPill(ctx, w, title, subtitle) {
    ctx.save();
    const boxW = Math.min(300, w * 0.32);
    ctx.fillStyle = "rgba(0, 0, 0, .56)";
    ctx.strokeStyle = "#7dfc8f";
    ctx.lineWidth = 1.5;
    ctx.fillRect(w - boxW - 16, 36, boxW, 42);
    ctx.strokeRect(w - boxW - 16, 36, boxW, 42);
    ctx.textAlign = "left";
    ctx.textBaseline = "top";
    ctx.font = "14px Menlo, Consolas, monospace";
    ctx.fillStyle = "#7dfc8f";
    ctx.fillText(title, w - boxW - 6, 43);
    ctx.font = "10px Menlo, Consolas, monospace";
    ctx.fillStyle = "#fef08a";
    ctx.fillText(subtitle, w - boxW - 6, 61);
    ctx.restore();
  }

  function drawCanyonTowerShape(ctx, kind, x, y, scale = 1, angle = -Math.PI / 2) {
    ctx.save();
    ctx.translate(x, y);
    ctx.scale(scale, scale);
    ctx.lineWidth = 2;
    ctx.strokeStyle = "#020617";
    ctx.shadowColor = "rgba(0, 0, 0, .55)";
    ctx.shadowBlur = 6;
    ctx.shadowOffsetY = 3;

    const colours = canyonTowerColours(kind);
    ctx.fillStyle = colours.base;
    roundPath(ctx, -20, 8, 40, 12, 4);
    ctx.fill();
    ctx.stroke();
    ctx.shadowBlur = 0;

    if (kind === "silo" || kind === "nulificator") {
      ctx.save();
      ctx.rotate(angle + Math.PI / 2);
      ctx.fillStyle = colours.body;
      ctx.beginPath();
      ctx.moveTo(0, -34);
      ctx.bezierCurveTo(11, -25, 12, -12, 6, 2);
      ctx.lineTo(-6, 2);
      ctx.bezierCurveTo(-12, -12, -11, -25, 0, -34);
      ctx.closePath();
      ctx.fill();
      ctx.stroke();
      ctx.fillStyle = colours.highlight;
      ctx.fillRect(-3, -19, 6, 18);
      ctx.fillStyle = colours.accent;
      ctx.beginPath();
      ctx.moveTo(-14, 2);
      ctx.lineTo(-4, -6);
      ctx.lineTo(-5, 5);
      ctx.closePath();
      ctx.fill();
      ctx.beginPath();
      ctx.moveTo(14, 2);
      ctx.lineTo(4, -6);
      ctx.lineTo(5, 5);
      ctx.closePath();
      ctx.fill();
      ctx.restore();
    } else if (kind === "aa" || kind === "gauss") {
      ctx.fillStyle = colours.body;
      ctx.beginPath();
      ctx.arc(0, 0, 16, 0, Math.PI * 2);
      ctx.fill();
      ctx.stroke();
      ctx.save();
      ctx.rotate(angle);
      ctx.strokeStyle = colours.accent;
      ctx.lineCap = "round";
      ctx.lineWidth = kind === "gauss" ? 7 : 5;
      ctx.beginPath();
      ctx.moveTo(4, -6);
      ctx.lineTo(34, -6);
      ctx.moveTo(4, 6);
      ctx.lineTo(34, 6);
      ctx.stroke();
      ctx.strokeStyle = "#020617";
      ctx.lineWidth = 2;
      ctx.beginPath();
      ctx.moveTo(4, -6);
      ctx.lineTo(34, -6);
      ctx.moveTo(4, 6);
      ctx.lineTo(34, 6);
      ctx.stroke();
      ctx.restore();
      ctx.fillStyle = colours.highlight;
      ctx.fillRect(-8, -5, 16, 7);
    } else if (kind === "tesla" || kind === "lab" || kind === "radar") {
      ctx.fillStyle = colours.body;
      ctx.beginPath();
      ctx.arc(0, 0, 17, 0, Math.PI * 2);
      ctx.fill();
      ctx.stroke();
      ctx.save();
      ctx.rotate(angle);
      ctx.strokeStyle = colours.accent;
      ctx.lineWidth = 3;
      ctx.beginPath();
      ctx.moveTo(-15, -15);
      ctx.lineTo(-3, -2);
      ctx.lineTo(7, -17);
      ctx.lineTo(3, 2);
      ctx.lineTo(19, 17);
      ctx.stroke();
      ctx.restore();
      ctx.fillStyle = colours.highlight;
      ctx.beginPath();
      ctx.arc(0, 0, 7, 0, Math.PI * 2);
      ctx.fill();
    } else if (kind === "goo" || kind === "oil") {
      ctx.fillStyle = colours.body;
      roundPath(ctx, -17, -13, 34, 25, 8);
      ctx.fill();
      ctx.stroke();
      ctx.save();
      ctx.rotate(angle);
      ctx.fillStyle = colours.accent;
      roundPath(ctx, 0, -6, 30, 12, 6);
      ctx.fill();
      ctx.stroke();
      ctx.restore();
      ctx.fillStyle = colours.highlight;
      ctx.beginPath();
      ctx.arc(-4, -4, 5, 0, Math.PI * 2);
      ctx.fill();
    } else if (kind === "chain" || kind === "gutling") {
      ctx.fillStyle = colours.body;
      roundPath(ctx, -18, -11, 36, 22, 5);
      ctx.fill();
      ctx.stroke();
      ctx.save();
      ctx.rotate(angle);
      ctx.strokeStyle = colours.accent;
      ctx.lineWidth = 3;
      ctx.lineCap = "round";
      for (let i = -5; i <= 5; i += 5) {
        ctx.beginPath();
        ctx.moveTo(5, i);
        ctx.lineTo(33, i);
        ctx.stroke();
      }
      ctx.restore();
      ctx.fillStyle = colours.highlight;
      ctx.fillRect(-9, -5, 13, 10);
    } else if (kind === "wall" || kind === "recycler") {
      ctx.fillStyle = colours.body;
      roundPath(ctx, -20, -16, 40, 32, 4);
      ctx.fill();
      ctx.stroke();
      ctx.fillStyle = colours.highlight;
      ctx.fillRect(-14, -9, 28, 6);
      ctx.fillRect(-14, 4, 28, 6);
      if (kind === "recycler") {
        ctx.strokeStyle = colours.accent;
        ctx.lineWidth = 3;
        ctx.beginPath();
        ctx.arc(0, 0, 10, 0.4, Math.PI * 1.65);
        ctx.stroke();
      }
    } else {
      ctx.fillStyle = colours.body;
      roundPath(ctx, -18, -10, 36, 20, 6);
      ctx.fill();
      ctx.stroke();
      ctx.save();
      ctx.rotate(angle);
      ctx.fillStyle = colours.accent;
      roundPath(ctx, 0, -5, 36, 10, 5);
      ctx.fill();
      ctx.stroke();
      ctx.fillStyle = colours.highlight;
      ctx.fillRect(6, -2, 24, 4);
      ctx.restore();
    }

    ctx.fillStyle = "rgba(255, 255, 255, .28)";
    ctx.beginPath();
    ctx.ellipse(-7, -8, 6, 3, -0.5, 0, Math.PI * 2);
    ctx.fill();
    ctx.restore();
  }

  function canyonTowerColours(kind) {
    const map = {
      missile: { base: "#854d0e", body: "#713f12", accent: "#fef08a", highlight: "#fde68a" },
      howitzer: { base: "#57534e", body: "#44403c", accent: "#d6d3d1", highlight: "#fafaf9" },
      tesla: { base: "#4c1d95", body: "#581c87", accent: "#c084fc", highlight: "#f5d0fe" },
      gutling: { base: "#334155", body: "#475569", accent: "#fef08a", highlight: "#cbd5e1" },
      nulificator: { base: "#450a0a", body: "#7f1d1d", accent: "#fb7185", highlight: "#fecdd3" },
      aa: { base: "#164e63", body: "#155e75", accent: "#67e8f9", highlight: "#cffafe" },
      goo: { base: "#14532d", body: "#166534", accent: "#86efac", highlight: "#dcfce7" },
      chain: { base: "#1e293b", body: "#334155", accent: "#cbd5e1", highlight: "#f8fafc" },
      gauss: { base: "#1e1b4b", body: "#312e81", accent: "#93c5fd", highlight: "#dbeafe" },
      oil: { base: "#1c1917", body: "#292524", accent: "#facc15", highlight: "#fde68a" },
      silo: { base: "#7f1d1d", body: "#ef4444", accent: "#fca5a5", highlight: "#fee2e2" },
      wall: { base: "#57534e", body: "#78716c", accent: "#d6d3d1", highlight: "#e7e5e4" },
      recycler: { base: "#14532d", body: "#166534", accent: "#86efac", highlight: "#bbf7d0" },
      radar: { base: "#155e75", body: "#0e7490", accent: "#67e8f9", highlight: "#cffafe" },
      lab: { base: "#312e81", body: "#4338ca", accent: "#a5b4fc", highlight: "#e0e7ff" },
    };
    return map[kind] || map.missile;
  }

  function drawCanyonEnemyShape(ctx, kind, x, y, scale = 1, progress = 0) {
    ctx.save();
    ctx.translate(x, y);
    ctx.scale(scale, scale);
    ctx.lineWidth = 2;
    ctx.strokeStyle = "#020617";
    if (kind === "air-tiny" || kind === "drone") {
      ctx.rotate(Math.sin(performance.now() / 180 + progress * 12) * 0.12);
      ctx.fillStyle = "#93c5fd";
      ctx.beginPath();
      ctx.moveTo(0, -15);
      ctx.lineTo(28, 4);
      ctx.lineTo(8, 7);
      ctx.lineTo(0, 15);
      ctx.lineTo(-8, 7);
      ctx.lineTo(-28, 4);
      ctx.closePath();
      ctx.fill();
      ctx.stroke();
      ctx.fillStyle = "#dbeafe";
      ctx.beginPath();
      ctx.arc(0, 0, 6, 0, Math.PI * 2);
      ctx.fill();
      ctx.stroke();
      drawRotor(ctx, -24, 5);
      drawRotor(ctx, 24, 5);
    } else if (kind === "air-small") {
      ctx.fillStyle = "#60a5fa";
      ctx.beginPath();
      ctx.moveTo(24, 0);
      ctx.lineTo(2, -7);
      ctx.lineTo(-17, -22);
      ctx.lineTo(-10, -5);
      ctx.lineTo(-28, -3);
      ctx.lineTo(-28, 3);
      ctx.lineTo(-10, 5);
      ctx.lineTo(-17, 22);
      ctx.lineTo(2, 7);
      ctx.closePath();
      ctx.fill();
      ctx.stroke();
      ctx.fillStyle = "#dbeafe";
      ctx.fillRect(-2, -3, 12, 6);
    } else if (kind === "air-medium") {
      ctx.fillStyle = "#64748b";
      roundPath(ctx, -24, -7, 48, 14, 7);
      ctx.fill();
      ctx.stroke();
      ctx.fillStyle = "#94a3b8";
      ctx.beginPath();
      ctx.moveTo(-5, -7);
      ctx.lineTo(9, -30);
      ctx.lineTo(15, -30);
      ctx.lineTo(8, -7);
      ctx.closePath();
      ctx.fill();
      ctx.stroke();
      ctx.beginPath();
      ctx.moveTo(-5, 7);
      ctx.lineTo(9, 30);
      ctx.lineTo(15, 30);
      ctx.lineTo(8, 7);
      ctx.closePath();
      ctx.fill();
      ctx.stroke();
      ctx.fillStyle = "#bfdbfe";
      ctx.fillRect(4, -4, 12, 8);
    } else if (kind === "tank" || kind === "ground-big") {
      ctx.fillStyle = "#9a3412";
      roundPath(ctx, -25, -11, 50, 24, 5);
      ctx.fill();
      ctx.stroke();
      ctx.fillStyle = "#f97316";
      roundPath(ctx, -13, -18, 26, 18, 5);
      ctx.fill();
      ctx.stroke();
      ctx.fillStyle = "#fed7aa";
      ctx.fillRect(9, -13, 27, 6);
      ctx.strokeRect(9, -13, 27, 6);
      ctx.fillStyle = "#020617";
      for (let i = -17; i <= 17; i += 11) {
        ctx.beginPath();
        ctx.arc(i, 13, 4, 0, Math.PI * 2);
        ctx.fill();
      }
    } else {
      ctx.fillStyle = "#365314";
      roundPath(ctx, -23, -11, 46, 23, 5);
      ctx.fill();
      ctx.stroke();
      ctx.fillStyle = "#a3e635";
      ctx.beginPath();
      ctx.moveTo(-14, -12);
      ctx.lineTo(10, -12);
      ctx.lineTo(20, -2);
      ctx.lineTo(13, 8);
      ctx.lineTo(-18, 8);
      ctx.lineTo(-24, -1);
      ctx.closePath();
      ctx.fill();
      ctx.stroke();
      ctx.fillStyle = "#020617";
      ctx.fillRect(-17, 12, 10, 5);
      ctx.fillRect(7, 12, 10, 5);
      ctx.fillStyle = "#bbf7d0";
      ctx.fillRect(-5, -8, 9, 5);
    }
    ctx.restore();
  }

  function drawRotor(ctx, x, y) {
    ctx.save();
    ctx.translate(x, y);
    ctx.rotate(performance.now() / 70);
    ctx.strokeStyle = "#dbeafe";
    ctx.lineWidth = 2;
    ctx.beginPath();
    ctx.moveTo(-9, 0);
    ctx.lineTo(9, 0);
    ctx.moveTo(0, -9);
    ctx.lineTo(0, 9);
    ctx.stroke();
    ctx.restore();
  }

  function roundPath(ctx, x, y, w, h, r) {
    const radius = Math.min(r, w / 2, h / 2);
    ctx.beginPath();
    ctx.moveTo(x + radius, y);
    ctx.lineTo(x + w - radius, y);
    ctx.quadraticCurveTo(x + w, y, x + w, y + radius);
    ctx.lineTo(x + w, y + h - radius);
    ctx.quadraticCurveTo(x + w, y + h, x + w - radius, y + h);
    ctx.lineTo(x + radius, y + h);
    ctx.quadraticCurveTo(x, y + h, x, y + h - radius);
    ctx.lineTo(x, y + radius);
    ctx.quadraticCurveTo(x, y, x + radius, y);
    ctx.closePath();
  }

  function drawCanyonBackdrop(ctx, w, h) {
    ctx.save();
    ctx.fillStyle = "rgba(120, 53, 15, .58)";
    ctx.beginPath();
    ctx.moveTo(0, h * 0.08);
    ctx.lineTo(w * 0.18, h * 0.22);
    ctx.lineTo(w * 0.36, h * 0.12);
    ctx.lineTo(w * 0.55, h * 0.28);
    ctx.lineTo(w * 0.75, h * 0.14);
    ctx.lineTo(w, h * 0.24);
    ctx.lineTo(w, h);
    ctx.lineTo(0, h);
    ctx.closePath();
    ctx.fill();
    ctx.fillStyle = "rgba(68, 64, 60, .45)";
    for (let i = 0; i < 36; i += 1) {
      const x = (i * 83) % w;
      const y = h * 0.2 + ((i * 47) % Math.max(1, h * 0.68));
      ctx.fillRect(x, y, 4 + (i % 4) * 3, 3 + (i % 3) * 2);
    }
    ctx.restore();
  }

  function canvasCSSSize(canvas, dpr = 1) {
    const rect = canvas.getBoundingClientRect();
    return {
      width: rect.width || canvas.width / dpr,
      height: rect.height || canvas.height / dpr,
    };
  }

  function drawPolyline(ctx, path, w, h) {
    if (!path.length) return;
    ctx.beginPath();
    ctx.moveTo((path[0].x || 0) * w, (path[0].y || 0) * h);
    for (let i = 1; i < path.length; i += 1) {
      ctx.lineTo((path[i].x || 0) * w, (path[i].y || 0) * h);
    }
  }

  function canyonBuildable(path, x, y) {
    if (!path || path.length < 2) return true;
    let best = Infinity;
    for (let i = 1; i < path.length; i += 1) {
      best = Math.min(best, distToSegment01(x, y, path[i - 1], path[i]));
    }
    return best > 0.075 && x > 0.04 && x < 0.96 && y > 0.08 && y < 0.94;
  }

  function canyonTowerAt(state, x, y) {
    let best = null;
    let bestDist = 0.055;
    for (const tower of state?.towers || []) {
      const d = Math.hypot((tower.x || 0) - x, (tower.y || 0) - y);
      if (d < bestDist) {
        best = tower;
        bestDist = d;
      }
    }
    return best;
  }

  function canyonAimAngle(tower, state, path) {
    const target = canyonTowerTarget(tower, state);
    if (target) return Math.atan2((target.y || 0) - (tower.y || 0), (target.x || 0) - (tower.x || 0));
    const road = nearestPathPoint(path || [], tower.x || 0, tower.y || 0);
    return Math.atan2(road.y - (tower.y || 0), road.x - (tower.x || 0));
  }

  function canyonTowerTarget(tower, state) {
    let best = null;
    let bestScore = -Infinity;
    for (const enemy of state?.enemies || []) {
      if ((enemy.health || 0) <= 0) continue;
      const air = !!enemy.air || String(enemy.kind || "").startsWith("air-");
      if (air && !canyonTowerHitsAir(tower.kind)) continue;
      if (!air && !canyonTowerHitsGround(tower.kind)) continue;
      if (Math.hypot((enemy.x || 0) - (tower.x || 0), (enemy.y || 0) - (tower.y || 0)) > (tower.range || 0.16)) continue;
      let score = enemy.progress || 0;
      if (air && canyonTowerHitsAir(tower.kind)) score += 2;
      if (score > bestScore) {
        best = enemy;
        bestScore = score;
      }
    }
    return best;
  }

  function canyonTowerHitsAir(kind) {
    return ["aa", "gauss", "goo", "nulificator", "silo", "radar", "lab"].includes(kind);
  }

  function canyonTowerHitsGround(kind) {
    return !["aa", "gauss"].includes(kind);
  }

  function nearestPathPoint(path, x, y) {
    let best = path[0] || { x: 0.5, y: 0.5 };
    let bestDist = Infinity;
    for (let i = 1; i < path.length; i += 1) {
      const a = path[i - 1];
      const b = path[i];
      const p = closestPointOnSegment01(x, y, a, b);
      const d = Math.hypot(x - p.x, y - p.y);
      if (d < bestDist) {
        best = p;
        bestDist = d;
      }
    }
    return best;
  }

  function closestPointOnSegment01(x, y, a, b) {
    const ax = a.x || 0;
    const ay = a.y || 0;
    const bx = b.x || 0;
    const by = b.y || 0;
    const dx = bx - ax;
    const dy = by - ay;
    const len = dx * dx + dy * dy;
    const t = len ? clamp(((x - ax) * dx + (y - ay) * dy) / len, 0, 1) : 0;
    return { x: ax + dx * t, y: ay + dy * t };
  }

  function distToSegment01(x, y, a, b) {
    const ax = a.x || 0;
    const ay = a.y || 0;
    const bx = b.x || 0;
    const by = b.y || 0;
    const dx = bx - ax;
    const dy = by - ay;
    const len = dx * dx + dy * dy;
    const t = len ? clamp(((x - ax) * dx + (y - ay) * dy) / len, 0, 1) : 0;
    const px = ax + dx * t;
    const py = ay + dy * t;
    return Math.hypot(x - px, y - py);
  }

  function drawWaveBanner(ctx, w, h, text) {
    ctx.save();
    ctx.textAlign = "center";
    ctx.textBaseline = "middle";
    ctx.font = `${Math.max(18, Math.floor(w / 30))}px Menlo, Consolas, monospace`;
    ctx.fillStyle = "#fef08a";
    ctx.fillText(text || "WAVE INCOMING", w / 2, h * 0.34);
    ctx.restore();
  }

  function drawAttractMode(ctx, w, h, state) {
    const t = performance.now() / 1000;
    const y = h * 0.30 + Math.sin(t * 2.2) * 5;
    ctx.save();
    ctx.fillStyle = "rgba(0, 0, 0, .78)";
    ctx.fillRect(w * 0.16, h * 0.25, w * 0.68, h * 0.32);
    ctx.strokeStyle = "#7dfc8f";
    ctx.strokeRect(w * 0.16, h * 0.25, w * 0.68, h * 0.32);
    drawPixelInvader(ctx, w * 0.36, y, Math.max(3, w / 180), 1, Math.floor(t * 10), 3);
    drawPixelInvader(ctx, w * 0.50, y, Math.max(3, w / 180), 2, Math.floor(t * 10), 3);
    drawPixelInvader(ctx, w * 0.64, y, Math.max(3, w / 180), 3, Math.floor(t * 10), 3);
    ctx.textAlign = "center";
    ctx.textBaseline = "middle";
    ctx.font = `${Math.max(18, Math.floor(w / 28))}px Menlo, Consolas, monospace`;
    ctx.fillStyle = "#7dfc8f";
    ctx.fillText("SPACE INVADERS", w / 2, h * 0.43);
    ctx.font = `${Math.max(11, Math.floor(w / 58))}px Menlo, Consolas, monospace`;
    ctx.fillStyle = "#fef08a";
    ctx.fillText(state.status === "name-required" ? "ENTER PILOT NAME" : "PRESS ENTER OR CLICK START", w / 2, h * 0.50);
    ctx.restore();
  }

  function invadersShake(model) {
    const left = (model.shakeUntil || 0) - performance.now();
    if (left <= 0) return { x: 0, y: 0 };
    const strength = Math.min(8, left / 45);
    return {
      x: Math.sin(left * 0.18) * strength,
      y: Math.cos(left * 0.24) * strength * 0.7,
    };
  }

  function drawPlayerCannon(ctx, x, y, unit, lives) {
    ctx.fillStyle = shipColour(lives);
    const rows = [
      "0001000",
      "0011100",
      "1111111",
      "1111111",
    ];
    const left = x - (rows[0].length * unit) / 2;
    const top = y - rows.length * unit;
    for (let row = 0; row < rows.length; row += 1) {
      for (let col = 0; col < rows[row].length; col += 1) {
        if (rows[row][col] === "1") ctx.fillRect(left + col * unit, top + row * unit, unit, unit);
      }
    }
  }

  function shipColour(lives) {
    if (lives >= 3) return "#7dfc8f";
    if (lives === 2) return "#facc15";
    if (lives === 1) return "#fb923c";
    return "#ef4444";
  }

  function makeShipExplosion(shipX, shipY, seed) {
    const bits = [];
    let n = (seed || 1) >>> 0;
    const rnd = () => {
      n = (1664525 * n + 1013904223) >>> 0;
      return n / 4294967296;
    };
    const sprite = [
      "0001000",
      "0011100",
      "1111111",
      "1111111",
    ];
    for (let row = 0; row < sprite.length; row += 1) {
      for (let col = 0; col < sprite[row].length; col += 1) {
        if (sprite[row][col] !== "1") continue;
        const angle = rnd() * Math.PI * 2;
        const speed = 0.08 + rnd() * 0.18;
        bits.push({
          x: shipX + (col - 3) * 0.006,
          y: shipY - (sprite.length - row) * 0.007,
          vx: Math.cos(angle) * speed,
          vy: Math.sin(angle) * speed - 0.05,
          spin: (rnd() - 0.5) * 8,
          colour: rnd() > 0.45 ? "#ef4444" : "#fef08a",
          born: performance.now(),
        });
      }
    }
    return bits;
  }

  function drawShipExplosion(ctx, model, w, h, unit) {
    const now = performance.now();
    model.explosion = (model.explosion || []).filter((bit) => now - bit.born < 1800);
    for (const bit of model.explosion) {
      const age = (now - bit.born) / 1000;
      const x = (bit.x + bit.vx * age) * w;
      const y = (bit.y + bit.vy * age + 0.18 * age * age) * h;
      const alpha = clamp(1 - age / 1.8, 0, 1);
      ctx.save();
      ctx.translate(x, y);
      ctx.rotate(bit.spin * age);
      ctx.globalAlpha = alpha;
      ctx.fillStyle = bit.colour;
      ctx.fillRect(-unit / 2, -unit / 2, unit, unit);
      ctx.restore();
    }
  }

  function drawBonusUFO(ctx, x, y, unit) {
    const rows = [
      "00111100",
      "01111110",
      "11111111",
      "10111101",
      "01011010",
    ];
    ctx.fillStyle = "#fb7185";
    const left = x - (rows[0].length * unit) / 2;
    const top = y - (rows.length * unit) / 2;
    for (let row = 0; row < rows.length; row += 1) {
      for (let col = 0; col < rows[row].length; col += 1) {
        if (rows[row][col] === "1") ctx.fillRect(left + col * unit, top + row * unit, unit, unit);
      }
    }
    ctx.fillStyle = "#fef08a";
    ctx.fillRect(left + unit * 2, top - unit * 1.2, unit * 4, unit);
  }

  function shotColour(shot) {
    if (shot.kind === "charge") return "#38bdf8";
    if (shot.kind === "ray") return "#fef08a";
    return "#fef08a";
  }

  function drawLaser(ctx, x, y, dir, color, shot = {}) {
    ctx.strokeStyle = color;
    ctx.lineWidth = shot.kind === "charge" ? 8 : shot.kind === "ray" ? 6 : 3;
    ctx.beginPath();
    ctx.moveTo(x, y);
    ctx.lineTo(x, y + dir * (shot.kind === "charge" ? 24 : 14));
    ctx.stroke();
    if (shot.kind === "charge") {
      ctx.save();
      ctx.globalAlpha = 0.35;
      ctx.fillStyle = color;
      ctx.beginPath();
      ctx.arc(x, y + dir * 24, 14, 0, Math.PI * 2);
      ctx.fill();
      ctx.restore();
    }
  }

  function drawInvadersOverlay(ctx, w, h, title, subtitle) {
    ctx.save();
    ctx.fillStyle = "rgba(0, 0, 0, .72)";
    ctx.fillRect(w * 0.18, h * 0.38, w * 0.64, h * 0.18);
    ctx.strokeStyle = "#7dfc8f";
    ctx.lineWidth = 2;
    ctx.strokeRect(w * 0.18, h * 0.38, w * 0.64, h * 0.18);
    ctx.textAlign = "center";
    ctx.textBaseline = "middle";
    ctx.font = `${Math.max(18, Math.floor(w / 28))}px Menlo, Consolas, monospace`;
    ctx.fillStyle = "#7dfc8f";
    ctx.fillText(title, w / 2, h * 0.445);
    ctx.font = `${Math.max(11, Math.floor(w / 58))}px Menlo, Consolas, monospace`;
    ctx.fillStyle = "#fef08a";
    ctx.fillText(subtitle, w / 2, h * 0.505);
    ctx.restore();
  }

  function drawInvadersGameOver(ctx, w, h, state, tab = "all") {
    const x = w * 0.17;
    const y = h * 0.13;
    const width = w * 0.66;
    const height = h * 0.72;
    ctx.save();
    ctx.fillStyle = "rgba(0, 0, 0, .86)";
    ctx.fillRect(x, y, width, height);
    ctx.strokeStyle = "#7dfc8f";
    ctx.lineWidth = 2;
    ctx.strokeRect(x, y, width, height);
    ctx.textAlign = "center";
    ctx.textBaseline = "top";
    ctx.font = `${Math.max(20, Math.floor(w / 26))}px Menlo, Consolas, monospace`;
    ctx.fillStyle = "#fb7185";
    ctx.fillText("GAME OVER", w / 2, y + 16);
    ctx.font = `${Math.max(12, Math.floor(w / 58))}px Menlo, Consolas, monospace`;
    ctx.fillStyle = "#fef08a";
    ctx.fillText(`FINAL SCORE ${padScore(state.score || 0)}  CONTINUE?`, w / 2, y + 58);

    const tabs = invadersLeaderboardTabs(w, h);
    drawArcadeButton(ctx, tabs.all, "ALL", tab === "all" ? "#fef08a" : "#7dfc8f");
    drawArcadeButton(ctx, tabs.daily, "DAILY", tab === "daily" ? "#fef08a" : "#7dfc8f");
    drawArcadeButton(ctx, tabs.weekly, "WEEK", tab === "weekly" ? "#fef08a" : "#7dfc8f");

    ctx.textAlign = "left";
    ctx.fillStyle = "#86efac";
    ctx.fillText("RANK", x + 34, y + 126);
    ctx.fillText("PILOT", x + width * 0.28, y + 126);
    ctx.fillText("SCORE", x + width * 0.56, y + 126);
    ctx.fillText("WAVE", x + width * 0.78, y + 126);
    const board = tab === "daily" ? state.dailyLeaderboard : tab === "weekly" ? state.weeklyLeaderboard : state.leaderboard;
    const scores = (board || []).slice(0, 10);
    if (!scores.length) {
      ctx.fillStyle = "#94a3b8";
      ctx.fillText("NO SCORES YET", x + 34, y + 158);
    }
    scores.forEach((entry, index) => {
      const rowY = y + 158 + index * 21;
      ctx.fillStyle = entry.name === state.player && entry.score === state.score ? "#fef08a" : "#bbf7d0";
      ctx.fillText(String(index + 1).padStart(2, "0"), x + 42, rowY);
      ctx.fillText(String(entry.name || "---").slice(0, 12), x + width * 0.28, rowY);
      ctx.fillText(padScore(entry.score || 0), x + width * 0.56, rowY);
      ctx.fillText(String(entry.wave || 1), x + width * 0.80, rowY);
    });

    const buttons = invadersGameOverButtons(w, h);
    drawArcadeButton(ctx, buttons.start, "START NEW GAME", "#7dfc8f");
    drawArcadeButton(ctx, buttons.exit, "EXIT", "#fef08a");
    ctx.restore();
  }

  function invadersGameOverButtons(w, h) {
    const bw = Math.min(220, w * 0.24);
    const bh = 36;
    const y = h * 0.78;
    return {
      start: { x: w / 2 - bw - 12, y, w: bw, h: bh },
      exit: { x: w / 2 + 12, y, w: bw, h: bh },
    };
  }

  function invadersLeaderboardTabs(w, h) {
    const bw = Math.min(88, w * 0.105);
    const bh = 26;
    const y = h * 0.245;
    return {
      all: { x: w / 2 - bw * 1.5 - 10, y, w: bw, h: bh },
      daily: { x: w / 2 - bw / 2, y, w: bw, h: bh },
      weekly: { x: w / 2 + bw / 2 + 10, y, w: bw, h: bh },
    };
  }

  function drawArcadeButton(ctx, box, label, colour) {
    ctx.strokeStyle = colour;
    ctx.fillStyle = "rgba(0, 0, 0, .9)";
    ctx.lineWidth = 2;
    ctx.fillRect(box.x, box.y, box.w, box.h);
    ctx.strokeRect(box.x, box.y, box.w, box.h);
    ctx.textAlign = "center";
    ctx.textBaseline = "middle";
    ctx.font = "12px Menlo, Consolas, monospace";
    ctx.fillStyle = colour;
    ctx.fillText(label, box.x + box.w / 2, box.y + box.h / 2);
  }

  function invadersGameOverActionAt(position, canvas) {
    const rect = canvas.getBoundingClientRect();
    const tabs = invadersLeaderboardTabs(rect.width, rect.height);
    if (pointInBox(position, tabs.all)) return "all";
    if (pointInBox(position, tabs.daily)) return "daily";
    if (pointInBox(position, tabs.weekly)) return "weekly";
    const buttons = invadersGameOverButtons(rect.width, rect.height);
    if (pointInBox(position, buttons.start)) return "start";
    if (pointInBox(position, buttons.exit)) return "exit";
    return "";
  }

  function pointInBox(point, box) {
    return point.x >= box.x && point.x <= box.x + box.w && point.y >= box.y && point.y <= box.y + box.h;
  }

  function drawStarNoise(ctx, w, h) {
    ctx.fillStyle = "rgba(125, 252, 143, .35)";
    for (let i = 0; i < 55; i += 1) {
      const x = (i * 97) % Math.max(1, w);
      const y = 52 + ((i * 53) % Math.max(1, h - 110));
      ctx.fillRect(x, y, 1, 1);
    }
  }

  function drawScanlines(ctx, w, h) {
    ctx.save();
    ctx.fillStyle = "rgba(22, 163, 74, .055)";
    for (let y = 0; y < h; y += 4) ctx.fillRect(0, y, w, 1);
    ctx.strokeStyle = "rgba(125, 252, 143, .22)";
    ctx.lineWidth = 2;
    ctx.strokeRect(8, 8, w - 16, h - 16);
    ctx.restore();
  }

  function padScore(score) {
    return String(score).padStart(5, "0");
  }

  function hashString(value) {
    let hash = 2166136261;
    for (let i = 0; i < value.length; i += 1) {
      hash ^= value.charCodeAt(i);
      hash = Math.imul(hash, 16777619);
    }
    return hash >>> 0;
  }

  function invadersKeys() {
    return { left: "ArrowLeft,a", right: "ArrowRight,d", fire: " ", charge: "c", nuke: "n" };
  }

  function isInvadersControlKey(key, keys) {
    return key === "p" || key === "P" || key === "r" || key === "R" || key === "m" || key === "M" ||
      keyMatches(key, keys.left) ||
      keyMatches(key, keys.right) ||
      keyMatches(key, keys.fire) ||
      keyMatches(key, keys.charge) ||
      keyMatches(key, keys.nuke);
  }

  function keyMatches(key, list) {
    return String(list || "").split(",").map((item) => item.trim()).some((item) => {
      if (!item && key === " ") return true;
      return item === key || item.toLowerCase() === key.toLowerCase();
    });
  }

  function keyLabel(list) {
    const first = String(list || "").split(",")[0] || "";
    if (first === " ") return "SPACE";
    return first.replace("Arrow", "").toUpperCase();
  }

  let invadersAudio = null;

  function toggleInvadersSound() {
    const muted = !invadersMuted();
    localStorage.setItem("invadersMuted", muted ? "1" : "0");
    if (!muted) ensureInvadersAudio();
    return muted;
  }

  function invadersMuted() {
    return localStorage.getItem("invadersMuted") === "1";
  }

  function ensureInvadersAudio() {
    if (invadersMuted()) return null;
    const AudioContext = window.AudioContext || window.webkitAudioContext;
    if (!AudioContext) return null;
    if (!invadersAudio) invadersAudio = new AudioContext();
    if (invadersAudio.state === "suspended") invadersAudio.resume().catch(() => {});
    return invadersAudio;
  }

  function playInvadersSound(kind) {
    const audio = ensureInvadersAudio();
    if (!audio) return;
    const now = audio.currentTime;
    const gain = audio.createGain();
    gain.connect(audio.destination);
    const osc = audio.createOscillator();
    osc.type = kind === "boom" || kind === "hit" ? "square" : "triangle";
    osc.connect(gain);
    const table = {
      laser: [880, 0.045, 0.035],
      charge: [220, 0.18, 0.07],
      boom: [90, 0.24, 0.10],
      hit: [130, 0.28, 0.12],
      ufo: [520, 0.20, 0.045],
      wave: [330, 0.22, 0.06],
      start: [660, 0.12, 0.045],
    };
    const [freq, dur, vol] = table[kind] || table.laser;
    osc.frequency.setValueAtTime(freq, now);
    osc.frequency.exponentialRampToValueAtTime(Math.max(40, freq * 0.42), now + dur);
    gain.gain.setValueAtTime(0.0001, now);
    gain.gain.exponentialRampToValueAtTime(vol, now + 0.012);
    gain.gain.exponentialRampToValueAtTime(0.0001, now + dur);
    osc.start(now);
    osc.stop(now + dur + 0.02);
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
