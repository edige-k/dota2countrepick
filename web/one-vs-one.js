const form = document.getElementById("form");
const heroInput = document.getElementById("heroInput");
const posInput = document.getElementById("pos");
const topInput = document.getElementById("top");
const errorEl = document.getElementById("error");
const resultsBody = document.getElementById("resultsBody");

loadHeroesIndex().then(() => makeAutocomplete(heroInput));

form.addEventListener("submit", async (e) => {
  e.preventDefault();
  errorEl.textContent = "";
  resultsBody.innerHTML = "";

  const heroKey = resolveHeroKey(heroInput);
  if (!heroKey) {
    errorEl.textContent = "Select a valid enemy hero from suggestions.";
    return;
  }

  try {
    const data = await postJSON("/api/one-vs-one", {
      hero: heroKey,
      pos: posInput.value,
      top: Number(topInput.value || 10),
    });
    renderResults(resultsBody, data.items || []);
  } catch (err) {
    errorEl.textContent = err.message;
  }
});
