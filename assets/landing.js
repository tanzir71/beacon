(() => {
  "use strict";
  const COUNTRY_LOOKUP = "https://get.geojs.io/v1/ip/country.json";
  const page = document.documentElement;
  const root = new URL(page.dataset.root, location.href);
  const valid = value => value === "en" || value === "bn";
  const get = key => { try { return localStorage.getItem(key); } catch { return null; } };
  const set = (key, value) => { try { localStorage.setItem(key, value); } catch { /* Preferences are optional. */ } };
  const explicit = new URLSearchParams(location.search).get("lang");
  if (valid(explicit)) set("beacon.lang", explicit);
  const stored = get("beacon.lang");
  const choice = valid(explicit) ? explicit : valid(stored) ? stored : null;
  const applyLanguage = language => {
    if (language !== page.dataset.locale) location.replace(new URL(`${language}/`, root).href);
  };
  if (choice && choice !== page.dataset.locale) {
    applyLanguage(choice);
    return;
  }
  let manualChoice = Boolean(choice);
  let lookupController;
  document.querySelectorAll("[data-language]").forEach(link => {
    link.addEventListener("click", () => {
      manualChoice = true;
      set("beacon.lang", link.dataset.language);
      lookupController?.abort();
    });
  });
  const savedTheme = get("beacon.theme");
  if (savedTheme === "day" || savedTheme === "night") page.dataset.theme = savedTheme;
  document.querySelector("[data-theme-toggle]").addEventListener("click", () => {
    const day = page.dataset.theme ? page.dataset.theme === "day" : matchMedia("(prefers-color-scheme: light)").matches;
    page.dataset.theme = day ? "night" : "day";
    set("beacon.theme", page.dataset.theme);
  });
  document.querySelectorAll("[data-reach]").forEach(button => {
    button.addEventListener("click", () => {
      document.querySelectorAll("[data-reach]").forEach(step => step.setAttribute("aria-pressed", String(step === button)));
    });
  });
  const share = document.querySelector("[data-share]");
  const platform = (navigator.userAgentData?.platform || navigator.platform || "").toLowerCase();
  const mobile = Boolean(navigator.userAgentData?.mobile) || /android|iphone|ipad|ipod|mobile/i.test(navigator.userAgent) || (platform.includes("mac") && navigator.maxTouchPoints > 1);
  const operatingSystem = platform.includes("win") ? "windows" : platform.includes("mac") ? "darwin" : platform.includes("linux") ? "linux" : "";
  share.hidden = !mobile;
  if (mobile) {
    share.style.display = "inline-flex";
    share.classList.add("phone-primary");
    document.querySelector("[data-phone-meta]").hidden = false;
  }
  share.addEventListener("click", async () => {
    const url = new URL(`${page.dataset.locale}/`, root).href;
    try {
      if (navigator.share) await navigator.share({ title: "Blackout Beacon", url });
      else {
        await navigator.clipboard.writeText(url);
        document.querySelector("[data-share-result]").textContent = share.dataset.copied;
      }
    } catch (error) {
      if (error.name !== "AbortError") location.href = `mailto:?subject=Blackout%20Beacon&body=${encodeURIComponent(url)}`;
    }
  });
  loadRelease();

  function validateRelease(value) {
    if (value === null || (typeof value === "object" && !Array.isArray(value) && (!value.assets || value.assets.length === 0))) return null;
    if (!value || Array.isArray(value) || typeof value.version !== "string" || !/^[A-Za-z0-9][A-Za-z0-9.+_-]{0,63}$/.test(value.version) || typeof value.date !== "string" || !/^\d{4}-\d{2}-\d{2}$/.test(value.date) || !Array.isArray(value.assets) || value.assets.length > 32) throw new Error("Invalid release metadata");
    if (new Date(value.date).toISOString().slice(0, 10) !== value.date) throw new Error("Invalid release date");
    const repository = new URL(document.querySelector("[data-downloads]").dataset.repository);
    const prefix = repository.pathname.replace(/\/$/, "") + "/releases/download/";
    const seen = new Set();
    for (const asset of value.assets) {
      if (!asset || !["windows", "linux", "darwin"].includes(asset.os) || !["amd64", "arm64"].includes(asset.arch) || !Number.isSafeInteger(asset.size) || asset.size <= 0 || typeof asset.sha256 !== "string" || !/^[a-f0-9]{64}$/i.test(asset.sha256) || typeof asset.url !== "string") throw new Error("Invalid release asset");
      const url = new URL(asset.url);
      if (url.protocol !== "https:" || url.origin !== repository.origin || url.username || url.password || url.search || url.hash || !url.pathname.startsWith(prefix) || seen.has(url.href)) throw new Error("Invalid release address");
      const parts = url.pathname.slice(prefix.length).split("/").map(decodeURIComponent);
      const tag = value.version.startsWith("v") ? value.version : "v" + value.version;
      if (parts.length !== 2 || ![value.version, tag].includes(parts[0]) || !/^beacon[-_][A-Za-z0-9.+_-]{1,180}$/.test(parts[1])) throw new Error("Invalid release artifact path");
      const name = parts[1];
      if (!new RegExp("[-_]" + asset.os + "[-_]" + asset.arch + "(?:[-_]setup)?\\.(?:exe|zip|tar\\.gz|deb|rpm)$").test(name)) throw new Error("Mismatched release platform");
      const validKind = asset.kind === "installer" && asset.os === "windows" && name.endsWith(".exe")
        || asset.kind === "archive" && name.endsWith(asset.os === "windows" ? ".zip" : ".tar.gz")
        || asset.os === "linux" && ["deb", "rpm"].includes(asset.kind) && name.endsWith("." + asset.kind);
      if (!validKind) throw new Error("Invalid release package kind");
      seen.add(url.href);
    }
    return value;
  }

  async function readRelease(response) {
    if (response.status === 404) return null;
    if (!response.ok || !response.body) throw new Error("Release information unavailable");
    const reader = response.body.getReader();
    const decoder = new TextDecoder("utf-8", { fatal: true });
    let text = "", size = 0;
    try {
      for (;;) {
        const chunk = await reader.read();
        if (chunk.done) break;
        size += chunk.value.byteLength;
        if (size > 128 * 1024) throw new Error("Release metadata is too large");
        text += decoder.decode(chunk.value, { stream: true });
      }
      text += decoder.decode();
      return text.trim() ? validateRelease(JSON.parse(text)) : null;
    } finally {
      await reader.cancel();
    }
  }

  async function loadRelease() {
    const downloads = document.querySelector("[data-downloads]");
    downloads.setAttribute("aria-busy", "true");
    const primary = document.querySelector("[data-download-primary]");
    const summary = downloads.querySelector("[data-release-summary]");
    primary.hidden = mobile;
    const label = downloads.dataset[operatingSystem] || downloads.dataset.generic;
    primary.textContent = label + " · " + downloads.dataset.soon;
    const controller = new AbortController();
    const timeout = setTimeout(() => controller.abort(), 3000);
    try {
      const response = await fetch(new URL(page.dataset.releasePath, root), {
        credentials: "omit", referrerPolicy: "no-referrer", cache: "no-store", redirect: "error", signal: controller.signal,
      });
      const release = await readRelease(response);
      if (!release) return;
      const options = downloads.querySelector("[data-release-options]");
      const names = { windows: "Windows", linux: "Linux", darwin: "macOS" };
      for (const os of ["windows", "linux", "darwin"]) {
        const assets = release.assets.filter(asset => asset.os === os);
        if (!assets.length) continue;
        const group = document.createElement("section");
        group.id = "download-" + os;
        const heading = document.createElement("h3");
        heading.textContent = names[os];
        group.append(heading);
        for (const asset of assets) {
          const row = document.createElement("div");
          row.dataset.releaseRow = "";
          const link = document.createElement("a");
          link.dataset.releaseAsset = "";
          link.href = asset.url;
          link.rel = "noreferrer noopener";
          link.textContent = `${names[os]} ${asset.arch} · ${asset.kind}`;
          const size = document.createElement("span");
          size.textContent = `${asset.size} B`;
          const checksum = document.createElement("code");
          checksum.textContent = "SHA-256: " + asset.sha256.toLowerCase();
          row.append(link, size, checksum);
          group.append(row);
        }
        options.append(group);
      }
      summary.textContent = release.version + " · " + release.date;
      options.hidden = false;
      downloads.querySelectorAll("[data-release-help]").forEach(element => { element.hidden = false; });
      if (!operatingSystem || release.assets.some(asset => asset.os === operatingSystem)) {
        const link = document.createElement("a");
        link.className = primary.className;
        link.dataset.downloadPrimary = "";
        link.textContent = label;
        link.href = operatingSystem ? "#download-" + operatingSystem : "#downloads";
        link.hidden = mobile;
        primary.replaceWith(link);
      }
      const notice = document.querySelector("[data-preview-notice]");
      notice.textContent = notice.dataset.availableNotice;
      document.querySelectorAll("p[data-release-notice]").forEach(element => { element.textContent = release.version + " · " + release.date; });
    } catch {
      summary.textContent = downloads.dataset.unavailable;
    } finally {
      clearTimeout(timeout);
      downloads.removeAttribute("aria-busy");
    }
  }
  if (!choice && page.dataset.landingRoot === "true") {
    const fallbackLanguage = () => {
      try {
        if (Intl.DateTimeFormat().resolvedOptions().timeZone === "Asia/Dhaka") return "bn";
      } catch { /* Browser language still works when time-zone detection is unavailable. */ }
      return (navigator.languages || [navigator.language]).some(language => /^bn(?:-|$)/i.test(language)) ? "bn" : "en";
    };
    lookupController = new AbortController();
    const timeout = setTimeout(() => lookupController.abort(), 1500);
    (async () => {
      let language;
      try {
        const response = await fetch(COUNTRY_LOOKUP, {
          credentials: "omit", referrerPolicy: "no-referrer", cache: "no-store",
          redirect: "error", signal: lookupController.signal,
        });
        if (!response.ok) throw new Error("Country lookup unavailable");
        const result = await response.json();
        if (typeof result?.country !== "string" || !/^[A-Z]{2}$/.test(result.country)) throw new Error("Invalid country response");
        language = result.country === "BD" ? "bn" : "en";
      } catch {
        language = fallbackLanguage();
      } finally {
        clearTimeout(timeout);
      }
      if (!manualChoice) applyLanguage(language);
    })();
  }
})();
