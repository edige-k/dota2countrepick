let HERO_INDEX = [];

function normalizeText(value) {
  return (value || "")
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, " ")
    .replace(/\s+/g, " ")
    .trim();
}

async function loadHeroesIndex() {
  if (HERO_INDEX.length) return HERO_INDEX;
  const res = await fetch("/api/heroes-index");
  if (!res.ok) throw new Error("Failed to load heroes index");
  HERO_INDEX = await res.json();
  return HERO_INDEX;
}

function makeAutocomplete(inputEl) {
  const wrap = inputEl.parentElement;
  const list = document.createElement("div");
  list.className = "autocomplete-list";
  list.style.display = "none";
  wrap.appendChild(list);

  function closeList() {
    list.style.display = "none";
    list.innerHTML = "";
  }

  function setSelected(hero) {
    inputEl.value = hero.localized_name;
    inputEl.dataset.selectedKey = hero.key;
    closeList();
  }

  inputEl.addEventListener("input", async () => {
    inputEl.dataset.selectedKey = "";
    const q = normalizeText(inputEl.value);
    if (!q) return closeList();
    const data = await loadHeroesIndex();
    const matches = data
      .filter((h) => h.normalized_name.startsWith(q))
      .slice(0, 12);
    if (!matches.length) return closeList();
    list.innerHTML = "";
    for (const hero of matches) {
      const item = document.createElement("div");
      item.className = "autocomplete-item";
      item.textContent = `${hero.localized_name} (${hero.key})`;
      item.addEventListener("click", () => setSelected(hero));
      list.appendChild(item);
    }
    list.style.display = "block";
  });

  inputEl.addEventListener("blur", () => {
    setTimeout(closeList, 150);
  });
}

function resolveHeroKey(inputEl) {
  const selected = inputEl.dataset.selectedKey || "";
  if (selected) return selected;
  const text = normalizeText(inputEl.value);
  if (!text) return "";
  const match = HERO_INDEX.find(
    (h) => h.normalized_name === text || normalizeText(h.key) === text
  );
  return match ? match.key : "";
}

async function postJSON(url, payload) {
  const res = await fetch(url, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(payload),
  });
  const data = await res.json();
  if (!res.ok || !data.ok) {
    throw new Error(data.error || "Request failed");
  }
  return data;
}

function renderResults(tableBodyEl, items) {
  tableBodyEl.innerHTML = "";
  for (const it of items) {
    const tr = document.createElement("tr");
    tr.innerHTML = `
      <td>${it.hero}</td>
      <td>${it.final_score.toFixed(4)}</td>
      <td>${it.avg_score.toFixed(4)}</td>
      <td>${it.coverage}/${it.enemy_count}</td>
      <td>${it.position}</td>
      <td>${it.confidence.toFixed(3)}</td>
      <td>${it.games}</td>
    `;
    tableBodyEl.appendChild(tr);
  }
}
