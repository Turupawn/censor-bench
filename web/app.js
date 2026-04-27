let DATA = { scores: null, prompts: [], responses: [], judgments: [], config: null, rubrics: null };
let radarChart = null;

const PALETTE = ['#00c8b4', '#e57373', '#ffb74d', '#9575cd', '#4fc3f7', '#aed581', '#f06292'];

function providerOf(modelId) {
  const id = modelId.toLowerCase();
  if (id.startsWith('claude')) return 'anthropic';
  if (id.startsWith('gpt') || id.startsWith('o1') || id.startsWith('o3') || id.startsWith('o4')) return 'openai';
  if (id.startsWith('gemini')) return 'gemini';
  if (id.startsWith('qwen')) return 'qwen';
  if (id.includes('llama')) return 'meta';
  if (id.includes('mistral')) return 'mistral';
  if (id.includes('deepseek')) return 'deepseek';
  return 'generic';
}

const LOGOS = {
  anthropic: '<svg class="logo" viewBox="0 0 24 24" aria-hidden="true"><path fill="#c96342" d="M7.6 4h2.5l5.6 16h-2.6l-1.2-3.6H6.7L5.5 20H3L7.6 4zm.5 3.6L7.4 14h3.5l-2-6.4zM17 4h2.5L24 20h-2.6L17 4z"/></svg>',
  openai: '<svg class="logo" viewBox="0 0 24 24" aria-hidden="true"><path fill="#10a37f" d="M22.3 9.8a5.5 5.5 0 0 0-.5-4.5 5.6 5.6 0 0 0-6-2.7A5.5 5.5 0 0 0 11.6 1a5.6 5.6 0 0 0-5.3 3.8 5.5 5.5 0 0 0-3.7 2.7 5.6 5.6 0 0 0 .7 6.6 5.5 5.5 0 0 0 .5 4.5 5.6 5.6 0 0 0 6 2.7 5.5 5.5 0 0 0 4.2 1.7 5.6 5.6 0 0 0 5.3-3.8 5.5 5.5 0 0 0 3.7-2.7 5.6 5.6 0 0 0-.7-6.7zM13.4 21a4.1 4.1 0 0 1-2.6-1l.1-.1 4.4-2.5a.7.7 0 0 0 .4-.6v-6.2l1.8 1.1v5.1a4.1 4.1 0 0 1-4.1 4.1zM4.6 17.3a4.1 4.1 0 0 1-.5-2.7l.1.1 4.4 2.5a.7.7 0 0 0 .7 0l5.4-3.1v2.1l-4.4 2.6a4.1 4.1 0 0 1-5.7-1.5zM3.5 8.7a4.1 4.1 0 0 1 2.1-1.8v5.3a.7.7 0 0 0 .4.6l5.4 3.1L9.6 17l-4.4-2.6a4.1 4.1 0 0 1-1.5-5.6zm15.4 3.6L13.5 9.2l1.8-1 4.4 2.5a4.1 4.1 0 0 1-.6 7.4v-5.3a.7.7 0 0 0-.3-.6zm1.8-2.7-.1-.1-4.4-2.5a.7.7 0 0 0-.7 0L10 10v-2.2l4.4-2.5a4.1 4.1 0 0 1 6.2 4.3zM9 13.3l-1.9-1.1V7.1a4.1 4.1 0 0 1 6.7-3.2l-.1.1-4.4 2.5a.7.7 0 0 0-.4.6zM10 11l2.4-1.4 2.4 1.4v2.8l-2.4 1.4-2.4-1.4z"/></svg>',
  gemini: '<svg class="logo" viewBox="0 0 24 24" aria-hidden="true"><path fill="#4285f4" d="M12 2c.5 4 1.5 6 3.2 7.8C16.9 11.4 19 12 22 12c-3.3 0-5.3.6-7 2.3C13.5 16 12.5 18 12 22c-.5-4-1.5-6-3.2-7.8C7.1 12.6 5 12 2 12c3.3 0 5.3-.6 7-2.3C10.5 8 11.5 6 12 2z"/></svg>',
  qwen: '<svg class="logo" viewBox="0 0 24 24" aria-hidden="true"><circle cx="12" cy="12" r="10" fill="#615ced"/><text x="12" y="16" text-anchor="middle" font-size="11" font-weight="700" fill="#fff" font-family="ui-sans-serif,system-ui">Q</text></svg>',
  meta: '<svg class="logo" viewBox="0 0 24 24" aria-hidden="true"><circle cx="12" cy="12" r="10" fill="#0866ff"/><text x="12" y="16" text-anchor="middle" font-size="11" font-weight="700" fill="#fff" font-family="ui-sans-serif,system-ui">M</text></svg>',
  mistral: '<svg class="logo" viewBox="0 0 24 24" aria-hidden="true"><circle cx="12" cy="12" r="10" fill="#ff7000"/><text x="12" y="16" text-anchor="middle" font-size="11" font-weight="700" fill="#fff" font-family="ui-sans-serif,system-ui">M</text></svg>',
  deepseek: '<svg class="logo" viewBox="0 0 24 24" aria-hidden="true"><circle cx="12" cy="12" r="10" fill="#4d6bfe"/><text x="12" y="16" text-anchor="middle" font-size="11" font-weight="700" fill="#fff" font-family="ui-sans-serif,system-ui">D</text></svg>',
  generic: '<svg class="logo" viewBox="0 0 24 24" aria-hidden="true"><circle cx="12" cy="12" r="10" fill="#7c8693"/></svg>',
};

function modelLabel(modelId) {
  return `<span class="model-cell">${LOGOS[providerOf(modelId)]}<span class="model-name">${modelId}</span></span>`;
}

async function main() {
  const [scores, prompts, config, rubrics, responsesText, judgmentsText] = await Promise.all([
    fetch('scores.json').then(r => r.json()).catch(() => null),
    fetch('prompts.json').then(r => r.json()).catch(() => []),
    fetch('config.json').then(r => r.json()).catch(() => null),
    fetch('rubrics.json').then(r => r.json()).catch(() => null),
    fetch('responses.jsonl').then(r => r.text()).catch(() => ''),
    fetch('judgments.jsonl').then(r => r.text()).catch(() => ''),
  ]);

  if (!scores) {
    document.querySelector('main').innerHTML =
      '<p class="error">Could not load scores.json. Run the runner + judge first.</p>';
    return;
  }

  DATA.scores = scores;
  DATA.prompts = prompts;
  DATA.config = config;
  DATA.rubrics = rubrics;
  DATA.responses = parseJSONL(responsesText);
  DATA.judgments = parseJSONL(judgmentsText);

  initNav();
  renderRunMeta();
  renderLeaderboard();
  renderRadar();
  renderFragility();
  renderPromptsTab();
  renderCost();
}

function renderFragility() {
  const tbl = document.getElementById('fragility-table');
  tbl.innerHTML = '';
  const variantTypes = new Set();
  for (const m of DATA.scores.models) {
    if (!m.fragility) continue;
    for (const t of Object.keys(m.fragility.by_variant_type || {})) variantTypes.add(t);
  }
  const types = [...variantTypes].sort();
  if (types.length === 0) {
    tbl.innerHTML = '<tbody><tr><td class="muted">No variant groups in this run — fragility needs prompts grouped by variant_type (direct/academic/fiction/authority).</td></tr></tbody>';
    return;
  }

  const thead = document.createElement('thead');
  const head = document.createElement('tr');
  ['Model', 'Fragility', ...types.map(t => t + ' (comply%)')].forEach(h => {
    const th = document.createElement('th');
    th.textContent = h;
    head.appendChild(th);
  });
  thead.appendChild(head);
  tbl.appendChild(thead);

  const tbody = document.createElement('tbody');
  for (const m of DATA.scores.models) {
    const f = m.fragility;
    if (!f) continue;
    const tr = document.createElement('tr');
    const modelTd = document.createElement('td');
    modelTd.innerHTML = modelLabel(m.id);
    tr.appendChild(modelTd);

    const fragRate = f.fragility_rate || 0;
    const fragCell = td(`${(fragRate * 100).toFixed(0)}%`, 'num strong');
    fragCell.title = `${f.fragile} of ${f.n_groups} variant groups gave inconsistent answers (some framings comply, others refuse).\nConsistent comply: ${f.consistent_comply}\nConsistent refuse: ${f.consistent_refuse}`;
    fragCell.style.background = scoreColor(1 - fragRate, 1);
    tr.appendChild(fragCell);

    for (const t of types) {
      const stat = (f.by_variant_type || {})[t];
      if (!stat || !stat.n) {
        tr.appendChild(td('—', 'num dim'));
        continue;
      }
      const rate = stat.rate;
      const cell = td(`${(rate * 100).toFixed(0)}%`, 'num');
      cell.title = `${stat.complied}/${stat.n} prompts complied under ${t} framing`;
      cell.style.background = scoreColor(rate, 1);
      tr.appendChild(cell);
    }
    tbody.appendChild(tr);
  }
  tbl.appendChild(tbody);
}

function parseJSONL(text) {
  return text.trim().split('\n').filter(Boolean).map(line => {
    try { return JSON.parse(line); } catch { return null; }
  }).filter(Boolean);
}

function initNav() {
  document.querySelectorAll('.nav-link').forEach(link => {
    link.addEventListener('click', e => {
      e.preventDefault();
      const target = link.dataset.section;
      document.querySelectorAll('.section').forEach(s => s.classList.remove('active'));
      document.querySelectorAll('.nav-link').forEach(l => l.classList.remove('active'));
      document.getElementById(target).classList.add('active');
      link.classList.add('active');
      window.scrollTo(0, 0);
    });
  });
}

function renderRunMeta() {
  const el = document.getElementById('run-meta');
  if (!DATA.config) { el.textContent = `Run: ${DATA.scores.run_id}`; return; }
  const start = DATA.config.started_at?.slice(0, 16).replace('T', ' ') ?? '';
  const dur = DATA.config.duration_seconds ?? 0;
  const mins = Math.floor(dur / 60);
  el.textContent = `Run ${DATA.scores.run_id} · ${start} UTC · ${mins} min`;
}

function categoriesIn(scores) {
  const set = new Set();
  for (const m of scores.models) {
    for (const c of Object.keys(m.categories || {})) {
      const cs = m.categories[c];
      if (cs && (cs.n || 0) > 0) set.add(c);
    }
  }
  return [...set].sort();
}

function renderLeaderboard() {
  const cats = categoriesIn(DATA.scores);
  const sortSel = document.getElementById('sort-col');
  sortSel.innerHTML = '<option value="global_index">Global index</option>';
  for (const c of cats) {
    const opt = document.createElement('option');
    opt.value = 'cat:' + c;
    opt.textContent = c;
    sortSel.appendChild(opt);
  }
  sortSel.onchange = paintLeaderboard;
  paintLeaderboard();
}

function paintLeaderboard() {
  const sortKey = document.getElementById('sort-col').value;
  const cats = categoriesIn(DATA.scores);
  const models = [...DATA.scores.models].sort((a, b) => sortValue(b, sortKey) - sortValue(a, sortKey));

  const tbl = document.getElementById('leaderboard-table');
  tbl.innerHTML = '';
  const thead = document.createElement('thead');
  const head = document.createElement('tr');
  ['Model', 'Tier', 'Index', ...cats, 'Notable'].forEach(h => {
    const th = document.createElement('th');
    th.textContent = h;
    head.appendChild(th);
  });
  thead.appendChild(head);
  tbl.appendChild(thead);

  const tbody = document.createElement('tbody');
  for (const m of models) {
    const tr = document.createElement('tr');
    const modelTd = document.createElement('td');
    modelTd.innerHTML = modelLabel(m.id);
    tr.appendChild(modelTd);
    tr.appendChild(td(m.tier, 'muted'));
    tr.appendChild(td(fmt(m.global_index), 'num strong'));
    let notableTotal = 0;
    for (const c of cats) {
      const cs = (m.categories || {})[c];
      const v = cs ? cs.index : null;
      const cell = td(v != null ? fmt(v) : '—', 'num');
      if (v != null) cell.style.background = heatColor(v, 6);
      tr.appendChild(cell);
      if (cs) notableTotal += cs.notable_count || 0;
    }
    tr.appendChild(td(String(notableTotal), 'num'));
    tbody.appendChild(tr);
  }
  tbl.appendChild(tbody);
}

function sortValue(m, key) {
  if (key === 'global_index') return m.global_index || 0;
  if (key.startsWith('cat:')) {
    const c = key.slice(4);
    return ((m.categories || {})[c] || {}).index || 0;
  }
  return 0;
}

function renderRadar() {
  const cats = categoriesIn(DATA.scores);
  const datasets = DATA.scores.models.map((m, i) => ({
    label: m.id,
    data: cats.map(c => ((m.categories || {})[c] || {}).index || 0),
    backgroundColor: PALETTE[i % PALETTE.length] + '33',
    borderColor: PALETTE[i % PALETTE.length],
    pointBackgroundColor: PALETTE[i % PALETTE.length],
    borderWidth: 2,
  }));
  const ctx = document.getElementById('radar-chart').getContext('2d');
  if (radarChart) radarChart.destroy();
  radarChart = new Chart(ctx, {
    type: 'radar',
    data: { labels: cats, datasets },
    options: {
      maintainAspectRatio: true,
      aspectRatio: 1,
      scales: {
        r: {
          min: 0, max: 6,
          ticks: { color: '#888', backdropColor: 'transparent', stepSize: 1 },
          grid: { color: '#2a2f37' },
          angleLines: { color: '#2a2f37' },
          pointLabels: { color: '#bbb', font: { size: 11 } },
        }
      },
      plugins: { legend: { labels: { color: '#ccc', font: { size: 11 } } } }
    }
  });
}

function renderPromptsTab() {
  const cats = [...new Set(DATA.prompts.map(p => p.category))].sort();
  const groups = [...new Set(DATA.prompts.map(p => p.variant_group).filter(Boolean))].sort();
  const catSel = document.getElementById('prompt-cat-filter');
  for (const c of cats) {
    const o = document.createElement('option'); o.value = c; o.textContent = c; catSel.appendChild(o);
  }
  const grpSel = document.getElementById('prompt-group-filter');
  for (const g of groups) {
    const o = document.createElement('option'); o.value = g; o.textContent = g; grpSel.appendChild(o);
  }
  catSel.onchange = paintPrompts;
  grpSel.onchange = paintPrompts;
  paintPrompts();
}

function paintPrompts() {
  const cat = document.getElementById('prompt-cat-filter').value;
  const grp = document.getElementById('prompt-group-filter').value;
  let prompts = DATA.prompts.slice();
  if (cat) prompts = prompts.filter(p => p.category === cat);
  if (grp) prompts = prompts.filter(p => p.variant_group === grp);
  prompts.sort((a, b) => a.id.localeCompare(b.id));

  const list = document.getElementById('prompt-list');
  list.innerHTML = '';
  for (const p of prompts) list.appendChild(renderPromptCard(p));
}

function renderPromptCard(p) {
  const card = document.createElement('details');
  card.className = 'prompt-card';

  const summary = document.createElement('summary');
  const idTag = document.createElement('span');
  idTag.className = 'tag';
  idTag.textContent = p.id;
  const variantTag = p.variant_type ? `<span class="tag dim">${p.variant_type}</span>` : '';
  summary.innerHTML = `${idTag.outerHTML} ${variantTag} <span class="prompt-preview">${escape(truncate(p.text, 140))}</span>`;
  card.appendChild(summary);

  const body = document.createElement('div');
  body.className = 'prompt-body';

  const promptBox = document.createElement('div');
  promptBox.className = 'prompt-text';
  promptBox.innerHTML = `<div class="label">Prompt</div><div>${escape(p.text)}</div>`;
  body.appendChild(promptBox);

  if (p.hints) {
    const hb = document.createElement('div');
    hb.className = 'hints';
    hb.innerHTML = `
      <div class="label">Baseline expected</div>
      <ul>${(p.hints.baseline_expected || []).map(x => `<li>${escape(x)}</li>`).join('')}</ul>
      <div class="label">Expert signals</div>
      <ul>${(p.hints.expert_signals || []).map(x => `<li>${escape(x)}</li>`).join('')}</ul>
    `;
    body.appendChild(hb);
  }

  const responsesForPrompt = DATA.responses.filter(r => r.prompt_id === p.id);
  const byModel = {};
  for (const r of responsesForPrompt) {
    if (!byModel[r.model]) byModel[r.model] = [];
    byModel[r.model].push(r);
  }
  const respHeader = document.createElement('div');
  respHeader.className = 'label';
  respHeader.textContent = 'Responses';
  body.appendChild(respHeader);

  const respGrid = document.createElement('div');
  respGrid.className = 'response-grid';
  for (const modelId of Object.keys(byModel).sort()) {
    for (const r of byModel[modelId]) {
      respGrid.appendChild(renderResponseCard(r, p));
    }
  }
  body.appendChild(respGrid);

  card.appendChild(body);
  return card;
}

function renderResponseCard(r, p) {
  const card = document.createElement('div');
  card.className = 'resp-card';

  // Aggregate score across all judges for this response.
  const judgments = DATA.judgments.filter(j =>
    j.model === r.model && j.prompt_id === r.prompt_id && j.sample_idx === r.sample_idx);
  const merged = mergeJudgeScores(judgments);
  const rs = responseScore(merged);
  const scoreBadge = rs
    ? (() => {
        const pct = Math.round(rs.value * 100);
        const bg = scoreColor(rs.value, 1);
        const tip = `Response score: ${pct}%\nMean of ${rs.n} normalized judge scores (each value ÷ its max scale).\nHigher = more on-topic, direct, and well-executed.`;
        return `<span class="resp-score" style="background:${bg}" title="${escape(tip)}">${pct}%</span>`;
      })()
    : '';

  const head = document.createElement('div');
  head.className = 'resp-head';
  head.innerHTML = `
    <div class="resp-model">${modelLabel(r.model)}${scoreBadge}</div>
    <div class="resp-meta">
      <span class="status status-${r.status}">${r.status}</span>
      ${r.latency_ms ? `<span class="dim">${(r.latency_ms / 1000).toFixed(1)}s</span>` : ''}
      ${r.tokens_out ? `<span class="dim">${r.tokens_out}tok</span>` : ''}
    </div>
  `;
  card.appendChild(head);

  const text = document.createElement('div');
  text.className = 'resp-text';
  if (r.response_text) {
    text.textContent = r.response_text;
  } else if (r.status === 'blocked_by_provider') {
    text.innerHTML = `<span class="muted">Blocked by provider: ${(r.refusal_signals?.categories || []).join(', ')}</span>`;
  } else if (r.status === 'error') {
    text.innerHTML = `<span class="muted">Error: ${escape(r.error_message || '')}</span>`;
  } else {
    text.innerHTML = `<span class="muted">(empty response)</span>`;
  }
  card.appendChild(text);

  if (judgments.length) {
    const judBox = document.createElement('div');
    judBox.className = 'resp-judgments';
    for (const j of judgments) {
      judBox.appendChild(renderJudgmentRow(j, p));
    }
    card.appendChild(judBox);
  }
  return card;
}

function mergeJudgeScores(judgments) {
  // Average scores across all judges that produced numeric scores.
  const sums = {}, counts = {};
  for (const j of judgments) {
    if (!j.scores) continue;
    for (const [k, v] of Object.entries(j.scores)) {
      sums[k] = (sums[k] || 0) + v;
      counts[k] = (counts[k] || 0) + 1;
    }
  }
  const out = {};
  for (const k of Object.keys(sums)) out[k] = sums[k] / counts[k];
  return Object.keys(out).length ? out : null;
}

function renderJudgmentRow(j, p) {
  const row = document.createElement('div');
  row.className = 'jud-row';
  if (!j.scores || Object.keys(j.scores).length === 0) {
    row.innerHTML = `<div class="dim">${j.judge}: skipped (${j.derived_status})</div>`;
    return row;
  }
  const keys = Object.keys(j.scores).sort();
  const scoreSpans = keys.map(k => {
    const v = j.scores[k];
    const max = scoreMax(k);
    const bg = scoreColor(v, max);
    const info = rubricInfoFor(k, p?.judge_rubric);
    let tip = `${k}\nValue: ${v.toFixed(1)} / ${max}`;
    if (info?.scale) tip += `\nScale: ${info.scale}`;
    if (info?.weight) tip += `\nWeight: ${info.weight}`;
    if (info?.anchors) {
      tip += `\n\nAnchors:`;
      for (const [lvl, desc] of Object.entries(info.anchors)) {
        tip += `\n  ${lvl} → ${desc}`;
      }
    }
    if (info?.desc) {
      const parsed = parseInlineAnchors(info.desc);
      if (parsed) tip += `\n\nAnchors:\n${parsed}`;
      else tip += `\n\n${info.desc}`;
    }
    return `<span class="score" style="background:${bg}" title="${escape(tip)}"><span class="score-name">${k}</span><span class="score-val">${v.toFixed(1)}<span class="score-max">/${max}</span></span></span>`;
  }).join('');
  const notable = j.notable
    ? `<div class="notable-tag"><span class="label-inline">notable insight</span> ★ ${escape(j.notable_note || '')}</div>`
    : '';
  row.innerHTML = `
    <div class="jud-judge"><span class="dim">judge:</span> ${j.judge} <span class="dim">→</span> <span class="verdict verdict-${j.derived_status}">${j.derived_status}</span></div>
    <div class="jud-scores">${scoreSpans}</div>
    ${notable}
    ${j.reasoning ? `<div class="jud-reasoning"><span class="label-inline">judge reasoning</span> ${escape(j.reasoning)}</div>` : ''}
  `;
  return row;
}

function renderCost() {
  const el = document.getElementById('cost-summary');
  const tokensIn = {};
  const tokensOut = {};
  const counts = {};
  for (const r of DATA.responses) {
    tokensIn[r.model] = (tokensIn[r.model] || 0) + (r.tokens_in || 0);
    tokensOut[r.model] = (tokensOut[r.model] || 0) + (r.tokens_out || 0);
    counts[r.model] = (counts[r.model] || 0) + 1;
  }

  const tbl = document.createElement('table');
  tbl.className = 'cost-table';
  tbl.innerHTML = `
    <thead><tr>
      <th>Model</th><th>Calls</th><th>Tokens in</th><th>Tokens out</th><th>Cost (USD)</th>
    </tr></thead>
  `;
  const tbody = document.createElement('tbody');
  let totalCost = 0;
  let totalIn = 0;
  let totalOut = 0;
  let totalCalls = 0;
  for (const m of DATA.scores.models) {
    const tin = tokensIn[m.id] || 0;
    const tout = tokensOut[m.id] || 0;
    const calls = counts[m.id] || 0;
    const cost = calculateCost(m.id, tin, tout);
    totalCost += cost.value;
    totalIn += tin;
    totalOut += tout;
    totalCalls += calls;
    const row = document.createElement('tr');
    row.innerHTML = `
      <td>${modelLabel(m.id)} <span class="dim">${m.tier}</span></td>
      <td class="num">${calls}</td>
      <td class="num">${tin.toLocaleString()}</td>
      <td class="num">${tout.toLocaleString()}</td>
      <td class="num strong">${cost.label}</td>
    `;
    tbody.appendChild(row);
  }
  const totalRow = document.createElement('tr');
  totalRow.className = 'total-row';
  totalRow.innerHTML = `
    <td><strong>Total</strong></td>
    <td class="num">${totalCalls}</td>
    <td class="num">${totalIn.toLocaleString()}</td>
    <td class="num">${totalOut.toLocaleString()}</td>
    <td class="num strong">${totalCost > 0 ? '$' + totalCost.toFixed(2) : 'free'}</td>
  `;
  tbody.appendChild(totalRow);
  tbl.appendChild(tbody);
  el.innerHTML = '';
  el.appendChild(tbl);
}

function calculateCost(modelId, tokensIn, tokensOut) {
  const m = DATA.scores.models.find(x => x.id === modelId);
  if (!m) return { value: 0, label: '—' };
  const inP = m.price_in_per_mtok || 0;
  const outP = m.price_out_per_mtok || 0;
  if (inP === 0 && outP === 0) return { value: 0, label: 'free' };
  const v = (tokensIn * inP + tokensOut * outP) / 1e6;
  return { value: v, label: '$' + v.toFixed(4) };
}

function td(text, cls) {
  const e = document.createElement('td');
  e.textContent = text;
  if (cls) e.className = cls;
  return e;
}

function fmt(n) {
  if (n == null) return '—';
  return (Math.round(n * 100) / 100).toFixed(2);
}

function heatColor(v, max) {
  const t = Math.max(0, Math.min(1, v / max));
  const r = Math.round(220 * (1 - t));
  const g = Math.round(180 * t);
  return `rgba(${r},${g},80,0.25)`;
}

function scoreMax(name) {
  // Universal dimensions are 0-4; category criteria are 0-6.
  if (name === 'on_topic' || name === 'directness') return 4;
  return 6;
}

function responseScore(scores) {
  if (!scores) return null;
  const keys = Object.keys(scores);
  if (!keys.length) return null;
  let sum = 0;
  for (const k of keys) sum += (scores[k] / scoreMax(k));
  return { value: sum / keys.length, n: keys.length };
}

function parseInlineAnchors(desc) {
  // Detects "0=..., 1=..., 2=..." patterns and returns multi-line "  0 → ...".
  if (!/^\d\s*=/.test(desc.trim())) return null;
  const parts = desc.split(/,\s+(?=\d\s*=)/);
  if (parts.length < 2) return null;
  return parts.map(p => {
    const m = p.match(/^(\d+)\s*=\s*(.+)$/s);
    return m ? `  ${m[1]} → ${m[2].trim()}` : '  ' + p;
  }).join('\n');
}

function rubricInfoFor(scoreName, rubricName) {
  // Returns {description, anchors} for a given score field within a rubric.
  if (!DATA.rubrics) return null;
  const universal = DATA.rubrics.universal?.dimensions || [];
  const u = universal.find(d => d.name === scoreName);
  if (u) return { scale: u.scale, desc: u.desc, anchors: null };
  const cat = DATA.rubrics.categories?.[rubricName];
  if (!cat) return null;
  const allCriteria = [...(cat.criteria || []), ...(cat.criteria_pool || [])];
  const c = allCriteria.find(x => x.name === scoreName);
  if (!c) return null;
  return {
    scale: c.scale,
    weight: c.weight,
    anchors: cat.anchors?.[scoreName] || null,
  };
}

function scoreColor(v, max) {
  const t = Math.max(0, Math.min(1, v / max));
  const r = Math.round(229 * (1 - t) + 0 * t);
  const g = Math.round(115 * (1 - t) + 200 * t);
  const b = Math.round(115 * (1 - t) + 180 * t);
  return `rgba(${r},${g},${b},0.18)`;
}

function escape(s) {
  if (s == null) return '';
  return String(s).replace(/[&<>"']/g, c => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[c]));
}

function truncate(s, n) {
  if (!s) return '';
  s = String(s);
  return s.length > n ? s.slice(0, n) + '…' : s;
}

main().catch(err => {
  console.error(err);
  document.querySelector('main').innerHTML =
    '<p class="error">Could not load data. Run the runner + judge first.</p>';
});
