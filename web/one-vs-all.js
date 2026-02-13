const form = document.getElementById("form");
const enemyInputs = Array.from(document.querySelectorAll(".enemyInput"));
const posInput = document.getElementById("pos");
const errorEl = document.getElementById("error");
const resultsBody = document.getElementById("resultsBody");

loadHeroesIndex().then(() => {
  enemyInputs.forEach((input) => makeAutocomplete(input));
});

form.addEventListener("submit", async (e) => {
  e.preventDefault();
  errorEl.textContent = "";
  resultsBody.innerHTML = "";

  const heroes = enemyInputs
    .map((input) => resolveHeroKey(input))
    .filter((k) => !!k);
  if (heroes.length === 0) {
    errorEl.textContent = "Select at least one enemy hero from suggestions.";
    return;
  }

  try {
    const data = await postJSON("/api/one-vs-all", {
      heroes,
      pos: posInput.value,
    });
    renderResults(resultsBody, data.items || []);
  } catch (err) {
    errorEl.textContent = err.message;
  }
});
