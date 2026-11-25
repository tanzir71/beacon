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
