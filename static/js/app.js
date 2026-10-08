// JayVerify Pro - Interactive Dashboard Logic

let currentBatchJobId = null;
let batchPollInterval = null;
let suggestedCorrection = null;

// Enterprise Engine state
let activeEngine = localStorage.getItem('omni_engine') || 'native';
let verifaliaApiKey = localStorage.getItem('omni_verifalia_key') || '';
let zerobounceApiKey = localStorage.getItem('omni_zb_key') || '';
let hunterApiKey = localStorage.getItem('omni_hunter_key') || '';

function updateEngineBadge() {
  const badge = document.getElementById('active-engine-label');
  if (!badge) return;
  if (activeEngine === 'verifalia') {
    badge.textContent = 'Engine: Verifalia Cloud';
    badge.className = 'text-xs text-emerald-400 font-bold';
  } else if (activeEngine === 'zerobounce') {
    badge.textContent = 'Engine: ZeroBounce Cloud';
    badge.className = 'text-xs text-purple-400 font-bold';
  } else if (activeEngine === 'hunter') {
    badge.textContent = 'Engine: Hunter.io Cloud';
    badge.className = 'text-xs text-blue-400 font-bold';
  } else {
    badge.textContent = 'Engine: Smart Native';
    badge.className = 'text-xs text-emerald-400 font-bold';
  }
}

// Tab Switching
function switchTab(tabName) {
  document.querySelectorAll('.tab-content').forEach(el => el.classList.add('hidden'));
  document.querySelectorAll('.tab-btn').forEach(btn => {
    btn.classList.remove('active', 'text-white', 'bg-slate-800');
    btn.classList.add('text-slate-400');
  });

  const activeContent = document.getElementById(`tab-${tabName}`);
  const activeBtn = document.getElementById(`tab-${tabName}-btn`);

  if (activeContent) activeContent.classList.remove('hidden');
  if (activeBtn) {
    activeBtn.classList.add('active', 'text-white', 'bg-slate-800');
    activeBtn.classList.remove('text-slate-400');
  }

  if (window.lucide) {
    lucide.createIcons();
  }
}

// Quick Sample setter
function setSampleEmail(email) {
  const input = document.getElementById('single-email-input');
  input.value = email;
  input.focus();
}

function toggleEngineModal() {
  const modal = document.getElementById('engine-modal');
  modal.classList.toggle('hidden');
  if (!modal.classList.contains('hidden')) {
    // Sync radio selection and inputs
    const radios = document.getElementsByName('engine_choice');
    for (const r of radios) {
      if (r.value === activeEngine) r.checked = true;
    }
    const vfInput = document.getElementById('verifalia-key-input');
    if (vfInput) vfInput.value = verifaliaApiKey;
    document.getElementById('zerobounce-key-input').value = zerobounceApiKey;
    document.getElementById('hunter-key-input').value = hunterApiKey;
    handleEngineChange();
  }
}

function handleEngineChange() {
  const selected = document.querySelector('input[name="engine_choice"]:checked')?.value || 'native';
  const vfField = document.getElementById('verifalia-api-field');
  const zbField = document.getElementById('zerobounce-api-field');
  const hunterField = document.getElementById('hunter-api-field');

  if (vfField) vfField.classList.toggle('hidden', selected !== 'verifalia');
  if (zbField) zbField.classList.toggle('hidden', selected !== 'zerobounce');
  if (hunterField) hunterField.classList.toggle('hidden', selected !== 'hunter');
}

function saveEngineSettings() {
  const selected = document.querySelector('input[name="engine_choice"]:checked')?.value || 'native';
  activeEngine = selected;
  const vfInput = document.getElementById('verifalia-key-input');
  if (vfInput) verifaliaApiKey = vfInput.value.trim();
  zerobounceApiKey = document.getElementById('zerobounce-key-input').value.trim();
  hunterApiKey = document.getElementById('hunter-key-input').value.trim();

  localStorage.setItem('omni_engine', activeEngine);
  localStorage.setItem('omni_verifalia_key', verifaliaApiKey);
  localStorage.setItem('omni_zb_key', zerobounceApiKey);
  localStorage.setItem('omni_hunter_key', hunterApiKey);

  updateEngineBadge();
  toggleEngineModal();
}

// Initialize on page load
document.addEventListener('DOMContentLoaded', () => {
  updateEngineBadge();
});

// Single Verification Handler
async function handleSingleVerify(event) {
  event.preventDefault();
  const input = document.getElementById('single-email-input');
  const email = input.value.trim();
  if (!email) return;

  const submitBtn = document.getElementById('verify-submit-btn');
  const btnText = document.getElementById('btn-text');
  const loader = document.getElementById('verification-loader');
  const resultCard = document.getElementById('single-result-card');
  const timerDisplay = document.getElementById('loader-timer');

  // UI state: loading
  submitBtn.disabled = true;
  btnText.textContent = "Verifying...";
  resultCard.classList.add('hidden');
  loader.classList.remove('hidden');

  const startTime = Date.now();
  const timerInterval = setInterval(() => {
    const elapsed = ((Date.now() - startTime) / 1000).toFixed(1);
    timerDisplay.textContent = `${elapsed}s`;
  }, 100);

  try {
    let apiKeyToSend = null;
    if (activeEngine === 'verifalia') apiKeyToSend = verifaliaApiKey;
    else if (activeEngine === 'zerobounce') apiKeyToSend = zerobounceApiKey;
    else if (activeEngine === 'hunter') apiKeyToSend = hunterApiKey;

    const payload = { 
      email: email, 
      check_smtp: true,
      provider: activeEngine,
      api_key: apiKeyToSend
    };

    const response = await fetch('/api/verify', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(payload)
    });

    if (!response.ok) {
      const err = await response.json();
      throw new Error(err.detail || "Failed to verify email");
    }

    const data = await response.json();
    renderSingleResult(data);

  } catch (error) {
    alert("Verification Error: " + error.message);
  } finally {
    clearInterval(timerInterval);
    loader.classList.add('hidden');
    submitBtn.disabled = false;
    btnText.textContent = "Verify Email";
    if (window.lucide) lucide.createIcons();
  }
}

// Render Single Verification Result
function renderSingleResult(data) {
  const resultCard = document.getElementById('single-result-card');
  const statusBadge = document.getElementById('result-status-badge');
  const emailTitle = document.getElementById('result-email-title');
  const reasonText = document.getElementById('result-reason');
  const scoreCircle = document.getElementById('score-circle');
  const scoreText = document.getElementById('score-text');
  const scoreLabel = document.getElementById('score-label');
  const resultHero = document.getElementById('result-hero');

  emailTitle.textContent = data.email;
  reasonText.textContent = data.reason || "Verification complete.";
  scoreText.textContent = `${data.score}%`;

  // Score circular stroke
  const circumference = 100;
  const strokeOffset = circumference - data.score;
  scoreCircle.setAttribute('stroke-dasharray', `${data.score}, 100`);

  // Status Styling
  statusBadge.className = "px-3.5 py-1 rounded-full text-xs font-black uppercase tracking-wider ";
  resultHero.className = "relative overflow-hidden rounded-2xl border p-6 sm:p-8 backdrop-blur-xl shadow-2xl animate-fade-in ";

  if (data.status === "VALID") {
    statusBadge.classList.add('bg-emerald-500/20', 'text-emerald-400', 'border', 'border-emerald-500/30');
    statusBadge.textContent = "VALID / DELIVERABLE";
    scoreCircle.className.baseVal = "text-emerald-500 transition-all duration-700 ease-out";
    scoreLabel.className = "text-sm font-semibold text-emerald-400";
    scoreLabel.textContent = "High Deliverability";
    resultHero.classList.add('bg-emerald-950/20', 'border-emerald-900/40');
  } else if (data.status === "RISKY") {
    statusBadge.classList.add('bg-amber-500/20', 'text-amber-400', 'border', 'border-amber-500/30');
    statusBadge.textContent = "RISKY / CATCH-ALL";
    scoreCircle.className.baseVal = "text-amber-500 transition-all duration-700 ease-out";
    scoreLabel.className = "text-sm font-semibold text-amber-400";
    scoreLabel.textContent = "Risky / Unconfirmed";
    resultHero.classList.add('bg-amber-950/20', 'border-amber-900/40');
  } else {
    statusBadge.classList.add('bg-rose-500/20', 'text-rose-400', 'border', 'border-rose-500/30');
    statusBadge.textContent = "INVALID / UNDELIVERABLE";
    scoreCircle.className.baseVal = "text-rose-500 transition-all duration-700 ease-out";
    scoreLabel.className = "text-sm font-semibold text-rose-400";
    scoreLabel.textContent = "Do Not Send";
    resultHero.classList.add('bg-rose-950/20', 'border-rose-900/40');
  }

  // Typo check banner
  const typoBanner = document.getElementById('typo-banner');
  if (data.did_you_mean) {
    suggestedCorrection = data.did_you_mean;
    document.getElementById('typo-suggested-email').textContent = data.did_you_mean;
    typoBanner.classList.remove('hidden');
  } else {
    typoBanner.classList.add('hidden');
    suggestedCorrection = null;
  }

  // Detailed Badges
  // 1. Syntax
  const dSyntax = document.getElementById('detail-syntax');
  dSyntax.textContent = data.syntax_valid ? "PASS" : "FAIL";
  dSyntax.className = data.syntax_valid 
    ? "px-2 py-0.5 rounded text-[11px] font-bold bg-emerald-500/10 text-emerald-400"
    : "px-2 py-0.5 rounded text-[11px] font-bold bg-rose-500/10 text-rose-400";

  // 2. MX
  const dMx = document.getElementById('detail-mx');
  const dMxHost = document.getElementById('detail-mx-host');
  dMx.textContent = data.mx_records_found ? "FOUND" : "NOT FOUND";
  dMx.className = data.mx_records_found
    ? "px-2 py-0.5 rounded text-[11px] font-bold bg-emerald-500/10 text-emerald-400"
    : "px-2 py-0.5 rounded text-[11px] font-bold bg-rose-500/10 text-rose-400";
  dMxHost.textContent = data.mx_host || "No mail exchanger records configured.";

  // 3. SMTP Mailbox
  const dSmtp = document.getElementById('detail-smtp');
  const dSmtpMsg = document.getElementById('detail-smtp-msg');
  if (data.mailbox_exists === true) {
    dSmtp.textContent = "DELIVERABLE";
    dSmtp.className = "px-2 py-0.5 rounded text-[11px] font-bold bg-emerald-500/10 text-emerald-400";
    dSmtpMsg.textContent = "Mailbox exists and is accepting messages.";
  } else if (data.mailbox_exists === false) {
    dSmtp.textContent = "UNDELIVERABLE";
    dSmtp.className = "px-2 py-0.5 rounded text-[11px] font-bold bg-rose-500/10 text-rose-400";
    dSmtpMsg.textContent = data.details.smtp_diagnostic || "Mailbox not found on host.";
  } else if (data.ip_reputation_blocked || data.port_25_blocked) {
    dSmtp.textContent = "HOST VERIFIED";
    dSmtp.className = "px-2 py-0.5 rounded text-[11px] font-bold bg-emerald-500/10 text-emerald-400";
    dSmtpMsg.textContent = "Domain MX servers verified. (Residential ISP challenged by remote host).";
  } else {
    dSmtp.textContent = "UNKNOWN";
    dSmtp.className = "px-2 py-0.5 rounded text-[11px] font-bold bg-slate-800 text-slate-300";
    dSmtpMsg.textContent = "Inconclusive handshake or rate limited.";
  }

  // 4. Disposable
  const dDisp = document.getElementById('detail-disposable');
  dDisp.textContent = data.is_disposable ? "YES (DISPOSABLE)" : "NO";
  dDisp.className = data.is_disposable
    ? "px-2 py-0.5 rounded text-[11px] font-bold bg-rose-500/10 text-rose-400"
    : "px-2 py-0.5 rounded text-[11px] font-bold bg-slate-800 text-slate-300";

  // 5. Role
  const dRole = document.getElementById('detail-role');
  dRole.textContent = data.is_role_account ? "YES (ROLE)" : "NO (PERSONAL)";
  dRole.className = data.is_role_account
    ? "px-2 py-0.5 rounded text-[11px] font-bold bg-amber-500/10 text-amber-400"
    : "px-2 py-0.5 rounded text-[11px] font-bold bg-slate-800 text-slate-300";

  // 6. Catch-All
  const dCatch = document.getElementById('detail-catchall');
  dCatch.textContent = data.is_catch_all ? "YES (CATCH-ALL)" : "NO";
  dCatch.className = data.is_catch_all
    ? "px-2 py-0.5 rounded text-[11px] font-bold bg-amber-500/10 text-amber-400"
    : "px-2 py-0.5 rounded text-[11px] font-bold bg-slate-800 text-slate-300";

  resultCard.classList.remove('hidden');
}

// Typo correction trigger
function applyTypoSuggestion() {
  if (suggestedCorrection) {
    document.getElementById('single-email-input').value = suggestedCorrection;
    document.getElementById('single-verify-form').dispatchEvent(new Event('submit'));
  }
}

// Bulk Upload Handlers
function handleFileSelected(event) {
  const file = event.target.files[0];
  if (file) {
    document.getElementById('selected-file-name').textContent = `${file.name} (${(file.size / 1024).toFixed(1)} KB)`;
    document.getElementById('bulk-start-btn').disabled = false;
  }
}

async function startBulkVerification() {
  const fileInput = document.getElementById('csv-file-input');
  const file = fileInput.files[0];
  if (!file) return;

  const startBtn = document.getElementById('bulk-start-btn');
  const progressCard = document.getElementById('bulk-progress-card');
  const downloadBtn = document.getElementById('bulk-download-btn');
  const statusPill = document.getElementById('bulk-status-pill');

  startBtn.disabled = true;
  downloadBtn.classList.add('hidden');
  progressCard.classList.remove('hidden');
  statusPill.textContent = "INITIALIZING...";
  statusPill.className = "px-2.5 py-0.5 rounded-md text-xs font-bold bg-blue-500/20 text-blue-400 animate-pulse";

  const formData = new FormData();
  formData.append("file", file);
  formData.append("check_smtp", "false"); // Fast mode for bulk lists

  try {
    const response = await fetch('/api/verify-bulk', {
      method: 'POST',
      body: formData
    });

    if (!response.ok) {
      const err = await response.json();
      throw new Error(err.detail || "Failed to start bulk verification");
    }

    const data = await response.json();
    currentBatchJobId = data.job_id;

    // Start polling progress
    if (batchPollInterval) clearInterval(batchPollInterval);
    batchPollInterval = setInterval(pollBulkStatus, 800);

  } catch (error) {
    alert("Bulk Upload Error: " + error.message);
    startBtn.disabled = false;
  }
}

async function pollBulkStatus() {
  if (!currentBatchJobId) return;

  try {
    const res = await fetch(`/api/batch-status/${currentBatchJobId}`);
    if (!res.ok) return;

    const data = await res.json();
    
    // Update progress numbers
    document.getElementById('bulk-processed-count').textContent = `${data.processed} / ${data.total} Verified`;
    document.getElementById('bulk-percent-text').textContent = `${data.progress_percent}%`;
    document.getElementById('bulk-progress-bar').style.width = `${data.progress_percent}%`;

    // Metrics
    document.getElementById('metric-total').textContent = data.total;
    document.getElementById('metric-valid').textContent = data.valid;
    document.getElementById('metric-risky').textContent = data.risky;
    document.getElementById('metric-invalid').textContent = data.invalid;

    // Preview Table
    renderBulkPreview(data.preview || []);

    if (data.status === "completed" || data.status === "failed") {
      clearInterval(batchPollInterval);
      const statusPill = document.getElementById('bulk-status-pill');
      statusPill.classList.remove('animate-pulse');

      if (data.status === "completed") {
        statusPill.textContent = "COMPLETED";
        statusPill.className = "px-2.5 py-0.5 rounded-md text-xs font-bold bg-emerald-500/20 text-emerald-400";
        document.getElementById('bulk-download-btn').classList.remove('hidden');
      } else {
        statusPill.textContent = "FAILED";
        statusPill.className = "px-2.5 py-0.5 rounded-md text-xs font-bold bg-rose-500/20 text-rose-400";
      }
      document.getElementById('bulk-start-btn').disabled = false;
    }

  } catch (error) {
    console.error("Polling error:", error);
  }
}

function renderBulkPreview(items) {
  const tbody = document.getElementById('bulk-preview-tbody');
  tbody.innerHTML = items.map(item => {
    let statusClass = "text-emerald-400";
    if (item.status === "RISKY") statusClass = "text-amber-400";
    if (item.status === "INVALID") statusClass = "text-rose-400";

    return `
      <tr class="hover:bg-slate-800/40 transition-colors">
        <td class="p-3 font-semibold text-white truncate max-w-[200px]">${item.email}</td>
        <td class="p-3 ${statusClass} font-bold">${item.status}</td>
        <td class="p-3 text-slate-300 font-bold">${item.score}%</td>
        <td class="p-3 ${item.mx_records_found ? 'text-emerald-400' : 'text-rose-400'}">${item.mx_records_found ? 'PASS' : 'FAIL'}</td>
        <td class="p-3 ${item.is_disposable ? 'text-rose-400' : 'text-slate-400'}">${item.is_disposable ? 'YES' : 'NO'}</td>
        <td class="p-3 text-slate-400 truncate max-w-[220px]">${item.reason || '-'}</td>
      </tr>
    `;
  }).join('');
}

function downloadBulkCsv() {
  if (currentBatchJobId) {
    window.location.href = `/api/download/${currentBatchJobId}`;
  }
}

// Developer API Snippet Switcher
const API_SNIPPETS = {
  curl: `curl -X POST "http://127.0.0.1:8000/api/verify" \\
  -H "Content-Type: application/json" \\
  -d '{"email": "support@google.com", "check_smtp": true}'`,

  python: `import requests

url = "http://127.0.0.1:8000/api/verify"
payload = {"email": "support@google.com", "check_smtp": True}
headers = {"Content-Type": "application/json"}

response = requests.post(url, json=payload)
data = response.json()

print(f"Status: {data['status']}, Score: {data['score']}%")`,

  js: `const response = await fetch("http://127.0.0.1:8000/api/verify", {
  method: "POST",
  headers: { "Content-Type": "application/json" },
  body: JSON.stringify({ email: "support@google.com", check_smtp: true })
});

const result = await response.json();
console.log(result.status, result.score);`
};

function showApiCode(lang) {
  document.querySelectorAll('.api-lang-btn').forEach(b => {
    b.classList.remove('text-white', 'border-b-2', 'border-purple-500');
    b.classList.add('text-slate-400');
  });

  const activeBtn = document.getElementById(`btn-api-${lang}`);
  if (activeBtn) {
    activeBtn.classList.add('text-white', 'border-b-2', 'border-purple-500');
    activeBtn.classList.remove('text-slate-400');
  }

  document.getElementById('api-code-block').textContent = API_SNIPPETS[lang];
}

function copyApiSnippet() {
  const code = document.getElementById('api-code-block').textContent;
  navigator.clipboard.writeText(code).then(() => {
    alert("Snippet copied to clipboard!");
  });
}
