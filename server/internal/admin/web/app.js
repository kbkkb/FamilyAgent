const $ = id => document.getElementById(id);

const state = {
  tab: 'dash',
  kind: 'chat',
  famSub: 'mem',
  providers: [],
  settings: null,
  users: [],
  conversations: [],
  selectedConvId: '',
  drawerModels: [], // [{ id, input_per_m, output_per_m, per_m_chars, per_image }]
  fetchedModels: [],
  playgroundOpen: { tts: false, image: false },
  pgRefImageDataUrl: '',
  usageRange: 'month',
  usageOffset: 0,
  usageLimit: 50,
  usageTotal: 0,
  usageInited: false,
  updPollTimer: null,
  toastTimer: null
};

const KIND_META = {
  chat: {
    label: '对话模型',
    addLabel: '添加对话供应商',
    testLabel: '测速',
    draftTestLabel: '测试主模型',
    emptyTitle: '尚未配置对话模型',
    emptyDesc: '添加一个或多个 AI 对话供应商，支持按优先级自动切换、逐模型独立定价与多 Key 轮换冷却。',
    priceHint: 'USD / 1M Tokens，留空继承默认价，填 0 为免费'
  },
  tts: {
    label: '语音合成 TTS',
    addLabel: '添加语音供应商',
    testLabel: '试听',
    draftTestLabel: '试听主模型',
    emptyTitle: '尚未配置云端语音合成',
    emptyDesc: '未配置时手机端自动使用系统免费 TTS；添加 OpenAI / Gemini / CosyVoice / Edge-TTS 网关即可启用拟真语音与多通道容灾。',
    priceHint: 'USD / 1M 字符，留空继承默认价，填 0 为免费'
  },
  image: {
    label: '图像生成',
    addLabel: '添加生图供应商',
    testLabel: '试画',
    draftTestLabel: '试画一张',
    emptyTitle: '尚未配置图像生成',
    emptyDesc: '支持 Gemini 原生生图、Google Imagen、OpenAI Images、OpenRouter 与硅基流动 FLUX/Kolors；配置后对话助手将自动解锁画图工具。',
    priceHint: 'USD / 张，留空继承默认价，填 0 为免费'
  }
};

const PRESETS = {
  chat: [
    { name: 'Google Gemini', protocol: 'gemini', url: 'https://generativelanguage.googleapis.com', inP: 0.30, outP: 2.50, audio: true, search: true,
      models: ['gemini-2.5-flash', 'gemini-2.5-flash-lite', 'gemini-2.5-pro'],
      prices: { 'gemini-2.5-flash': { input_per_m: 0.30, output_per_m: 2.50 }, 'gemini-2.5-flash-lite': { input_per_m: 0.10, output_per_m: 0.40 }, 'gemini-2.5-pro': { input_per_m: 1.25, output_per_m: 10.00 } } },
    { name: 'OpenAI', protocol: 'openai', url: 'https://api.openai.com/v1', inP: 0.40, outP: 1.60, audio: false, search: false,
      models: ['gpt-4.1-mini', 'gpt-4o-mini', 'gpt-4.1'],
      prices: { 'gpt-4.1-mini': { input_per_m: 0.40, output_per_m: 1.60 }, 'gpt-4o-mini': { input_per_m: 0.15, output_per_m: 0.60 }, 'gpt-4.1': { input_per_m: 2.00, output_per_m: 8.00 } } },
    { name: 'DeepSeek', protocol: 'openai', url: 'https://api.deepseek.com/v1', inP: 0.27, outP: 1.10, audio: false, search: false,
      models: ['deepseek-chat', 'deepseek-reasoner'],
      prices: { 'deepseek-chat': { input_per_m: 0.27, output_per_m: 1.10 }, 'deepseek-reasoner': { input_per_m: 0.55, output_per_m: 2.19 } } },
    { name: 'OpenRouter', protocol: 'openai', url: 'https://openrouter.ai/api/v1', inP: 0.30, outP: 1.50, audio: false, search: false,
      models: ['google/gemini-2.5-flash', 'openai/gpt-4.1-mini'] },
    { name: '硅基流动', protocol: 'openai', url: 'https://api.siliconflow.cn/v1', inP: 0.15, outP: 0.60, audio: false, search: false,
      models: ['Qwen/Qwen2.5-72B-Instruct', 'deepseek-ai/DeepSeek-V3'] },
    { name: '通义千问', protocol: 'openai', url: 'https://dashscope.aliyuncs.com/compatible-mode/v1', inP: 0.20, outP: 0.80, audio: false, search: false,
      models: ['qwen-plus', 'qwen-turbo'] },
    { name: '智谱 GLM', protocol: 'openai', url: 'https://open.bigmodel.cn/api/paas/v4', inP: 0.14, outP: 0.56, audio: false, search: false,
      models: ['glm-4-flash', 'glm-4-plus'],
      prices: { 'glm-4-flash': { input_per_m: 0, output_per_m: 0 } } },
    { name: 'Moonshot Kimi', protocol: 'openai', url: 'https://api.moonshot.cn/v1', inP: 0.60, outP: 2.50, audio: false, search: false,
      models: ['moonshot-v1-8k'] },
    { name: '本地 Ollama', protocol: 'openai', url: 'http://127.0.0.1:11434/v1', inP: 0, outP: 0, audio: false, search: false,
      models: ['qwen2.5:7b'], prices: { 'qwen2.5:7b': { input_per_m: 0, output_per_m: 0 } } }
  ],
  tts: [
    { name: 'OpenAI TTS', protocol: 'openai', url: 'https://api.openai.com/v1', inP: 15.0,
      extra: { voice: 'coral', response_format: 'mp3', speed: 1.0 },
      models: ['gpt-4o-mini-tts', 'tts-1', 'tts-1-hd'],
      prices: { 'tts-1': { per_m_chars: 15.0 }, 'tts-1-hd': { per_m_chars: 30.0 } } },
    { name: 'Gemini 原生 TTS', protocol: 'gemini', url: 'https://generativelanguage.googleapis.com', inP: 0.50,
      extra: { voice: 'Kore', response_format: 'wav', speed: 1.0 },
      models: ['gemini-2.5-flash-preview-tts', 'gemini-2.5-pro-preview-tts'] },
    { name: '硅基流动 CosyVoice', protocol: 'openai', url: 'https://api.siliconflow.cn/v1', inP: 7.0,
      extra: { voice: 'FunAudioLLM/CosyVoice2-0.5B:alex', response_format: 'mp3', speed: 1.0 },
      models: ['FunAudioLLM/CosyVoice2-0.5B', 'IndexTeam/IndexTTS-2'] },
    { name: '自建 Edge-TTS 网关', protocol: 'openai', url: 'http://127.0.0.1:5050/v1', inP: 0,
      extra: { voice: 'zh-CN-XiaoxiaoNeural', response_format: 'mp3', speed: 1.0 },
      models: ['tts-1'], prices: { 'tts-1': { per_m_chars: 0 } } }
  ],
  image: [
    { name: 'Gemini 原生生图', protocol: 'gemini', url: 'https://generativelanguage.googleapis.com', inP: 0.039,
      extra: { api_mode: 'gemini_generate_content', default_size: '1024x1024', default_quality: '' },
      models: ['gemini-2.5-flash-image', 'gemini-3-pro-image-preview'],
      prices: { 'gemini-2.5-flash-image': { per_image: 0.039 }, 'gemini-3-pro-image-preview': { per_image: 0.134 } } },
    { name: 'Google Imagen', protocol: 'gemini', url: 'https://generativelanguage.googleapis.com', inP: 0.03,
      extra: { api_mode: 'gemini_imagen', default_size: '1024x1024', default_quality: '' },
      models: ['imagen-3.0-generate-002', 'imagen-4.0-generate-001'],
      prices: { 'imagen-3.0-generate-002': { per_image: 0.03 }, 'imagen-4.0-generate-001': { per_image: 0.04 } } },
    { name: 'OpenAI Images', protocol: 'openai', url: 'https://api.openai.com/v1', inP: 0.04,
      extra: { api_mode: 'openai_images', default_size: '1024x1024', default_quality: 'medium' },
      models: ['gpt-image-1', 'dall-e-3'],
      prices: { 'gpt-image-1': { per_image: 0.042 }, 'dall-e-3': { per_image: 0.04 } } },
    { name: 'OpenRouter 生图', protocol: 'openai', url: 'https://openrouter.ai/api/v1', inP: 0.04,
      extra: { api_mode: 'openai_chat', default_size: '1024x1024', default_quality: '' },
      models: ['google/gemini-2.5-flash-image-preview'] },
    { name: '硅基流动 FLUX / Kolors', protocol: 'openai', url: 'https://api.siliconflow.cn/v1', inP: 0,
      extra: { api_mode: 'openai_images', default_size: '1024x1024', default_quality: '' },
      models: ['Kwai-Kolors/Kolors', 'black-forest-labs/FLUX.1-schnell', 'black-forest-labs/FLUX.1-dev'],
      prices: { 'Kwai-Kolors/Kolors': { per_image: 0 }, 'black-forest-labs/FLUX.1-schnell': { per_image: 0 } } },
    { name: '智谱 CogView', protocol: 'openai', url: 'https://open.bigmodel.cn/api/paas/v4', inP: 0.014,
      extra: { api_mode: 'openai_images', default_size: '1024x1024', default_quality: '' },
      models: ['cogview-4-250304', 'cogview-3-flash'],
      prices: { 'cogview-3-flash': { per_image: 0 } } }
  ]
};

const VOICE_SUGGESTIONS = {
  openai: ['alloy', 'ash', 'coral', 'nova', 'sage', 'shimmer', 'zh-CN-XiaoxiaoNeural', 'zh-CN-YunxiNeural'],
  gemini: ['Kore', 'Puck', 'Zephyr', 'Aoede', 'Charon', 'Fenrir', 'Leda']
};

function esc(s) {
  return String(s ?? '').replace(/[&<>"']/g, c => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[c]));
}

function jsStr(s) {
  return esc(JSON.stringify(String(s ?? '')));
}

function fmtUSD(v, digits = 3) {
  const n = Number(v || 0);
  if (n === 0) return '$0.00';
  if (n < 0.01) return '$' + n.toFixed(4);
  return '$' + n.toFixed(digits);
}

function fmtUnitPrice(v) {
  const n = Number(v);
  if (!Number.isFinite(n)) return '—';
  if (n === 0) return '免费';
  if (n < 0.01) return '$' + n.toFixed(4).replace(/0+$/, '');
  const s3 = n.toFixed(3);
  return '$' + (s3.endsWith('0') ? n.toFixed(2) : s3);
}

function toast(msg) {
  const el = $('toast');
  el.textContent = msg;
  el.classList.remove('hidden');
  clearTimeout(state.toastTimer);
  state.toastTimer = setTimeout(() => el.classList.add('hidden'), 3200);
}

async function api(url, opts = {}) {
  const res = await fetch(url, {
    headers: { 'Content-Type': 'application/json', ...(opts.headers || {}) },
    ...opts
  });
  if (res.status === 401 && !url.endsWith('/login')) {
    showLogin();
    throw new Error('登录状态已失效');
  }
  const ct = res.headers.get('content-type') || '';
  if (ct.includes('application/json')) {
    const data = await res.json();
    if (!res.ok) throw new Error(data.error || ('HTTP ' + res.status));
    return data;
  }
  if (!res.ok) throw new Error('HTTP ' + res.status);
  return res;
}

function showLogin() {
  stopProgressPoll();
  $('loginView').classList.remove('hidden');
  $('appView').classList.add('hidden');
}

function showApp(me) {
  $('loginView').classList.add('hidden');
  $('appView').classList.remove('hidden');
  $('adminWho').textContent = me.username || 'admin';
  $('serverVerTag').textContent = me.server_version || '运行中';
  $('totpState').textContent = me.totp_enabled ? '两步验证状态：已开启' : '两步验证状态：未开启';
  switchTab('dash');
}

async function doLogin() {
  $('loginErr').textContent = '';
  const btn = $('loginBtn');
  btn.disabled = true;
  try {
    await api('/admin/api/login', {
      method: 'POST',
      body: JSON.stringify({
        username: $('loginUser').value.trim(),
        password: $('loginPass').value,
        totp_code: $('loginTotp').value.trim()
      })
    });
    $('loginPass').value = '';
    $('loginTotp').value = '';
    showApp(await api('/admin/api/me'));
  } catch (e) {
    $('loginErr').textContent = e.message;
  } finally {
    btn.disabled = false;
  }
}

async function doLogout() {
  try { await api('/admin/api/logout', { method: 'POST' }); } catch {}
  showLogin();
}

function switchTab(tab) {
  state.tab = tab;
  stopProgressPoll();
  document.querySelectorAll('.nav-item').forEach(b => b.classList.toggle('active', b.dataset.tab === tab));
  document.querySelectorAll('.tab-view').forEach(s => s.classList.toggle('hidden', s.id !== 'tab-' + tab));
  if (tab === 'dash') loadDashboard();
  else if (tab === 'usage') initUsageTab();
  else if (tab === 'models') loadModelsView();
  else if (tab === 'prompts' || tab === 'tools') loadSettingsCache(true);
  else if (tab === 'budget') loadBudgetView();
  else if (tab === 'members') loadMembersTab();
  else if (tab === 'family') loadFamilyTab();
  else if (tab === 'records') initRecordsTab();
  else if (tab === 'profiles') loadProfilesTab();
  else if (tab === 'update') loadUpdateTab(false);
}

function openModelsKind(kind, openAdd = false) {
  state.kind = kind;
  switchTab('models');
  if (openAdd) setTimeout(() => openProviderDrawer(null, kind), 80);
}

// --- 1. Dashboard ---
async function loadDashboard() {
  try {
    const d = await api('/admin/api/dashboard');
    const b = d.budget || {};
    $('noProviderAlert').classList.toggle('hidden', !!d.has_provider);

    const dayPct = b.daily_hard_usd > 0 ? Math.min(100, (b.daily_used_usd / b.daily_hard_usd) * 100) : 0;
    const monPct = b.monthly_hard_usd > 0 ? Math.min(100, (b.monthly_used_usd / b.monthly_hard_usd) * 100) : 0;
    const meterCls = p => p >= 95 ? 'danger' : p >= 75 ? 'warn' : '';
    const ch = d.channels || {};
    const readyCount = ['chat', 'tts', 'image'].filter(k => ch[k] && ch[k].enabled).length;

    $('dashKpis').innerHTML = `
      <div class="card kpi-card">
        <div class="kpi-label">今日估算消耗</div>
        <div class="kpi-value num">${fmtUSD(b.daily_used_usd, 3)}</div>
        <div class="kpi-foot num">硬上限 ${b.daily_hard_usd > 0 ? '$' + Number(b.daily_hard_usd).toFixed(2) : '不限'}</div>
        <div class="meter ${meterCls(dayPct)}"><i style="width:${dayPct.toFixed(1)}%"></i></div>
      </div>
      <div class="card kpi-card">
        <div class="kpi-label">本月估算消耗</div>
        <div class="kpi-value num">${fmtUSD(b.monthly_used_usd, 2)}</div>
        <div class="kpi-foot num">硬上限 ${b.monthly_hard_usd > 0 ? '$' + Number(b.monthly_hard_usd).toFixed(2) : '不限'}</div>
        <div class="meter ${meterCls(monPct)}"><i style="width:${monPct.toFixed(1)}%"></i></div>
      </div>
      <div class="card kpi-card">
        <div class="kpi-label">已就绪能力</div>
        <div class="kpi-value num">${readyCount} / 3</div>
        <div class="kpi-foot">对话 · 语音合成 · 图像生成</div>
      </div>
      <div class="card kpi-card">
        <div class="kpi-label">家庭成员与设备</div>
        <div class="kpi-value num">${d.member_count || 0} <span class="muted" style="font-weight:500">人</span></div>
        <div class="kpi-foot num">${d.active_devices || 0} 台在线授权设备</div>
      </div>
    `;

    const tileDefs = [
      { kind: 'chat', title: '对话模型', empty: '未配置', icon: '<path d="M21 15a2 2 0 0 1-2 2H7l-4 4V5a2 2 0 0 1 2-2h14a2 2 0 0 1 2 2Z"/>' },
      { kind: 'tts', title: '语音合成 TTS', empty: '使用手机系统语音', icon: '<polygon points="11 5 6 9 2 9 2 15 6 15 11 19 11 5"/><path d="M15.54 8.46a5 5 0 0 1 0 7.07"/><path d="M19.07 4.93a10 10 0 0 1 0 14.14"/>' },
      { kind: 'image', title: '图像生成', empty: '未配置（对话暂不可生图）', icon: '<rect x="3" y="3" width="18" height="18" rx="3"/><circle cx="9" cy="9" r="2"/><path d="m21 15-3.086-3.086a2 2 0 0 0-2.828 0L6 21"/>' }
    ];
    $('dashChannels').innerHTML = tileDefs.map(t => {
      const info = ch[t.kind] || {};
      const sub = info.enabled
        ? `${esc(info.active_provider)} · <span class="mono">${esc(info.active_model)}</span>`
        : esc(t.empty);
      const status = info.enabled
        ? `<span class="status-dot">${info.legacy ? '旧版' : (info.count + ' 通道')}</span>`
        : `<span class="status-dot off">未启用</span>`;
      return `
        <div class="channel-tile" onclick="openModelsKind('${t.kind}')">
          <div class="row-nowrap" style="gap:11px;min-width:0">
            <div class="channel-icon"><svg class="ic" viewBox="0 0 24 24">${t.icon}</svg></div>
            <div style="min-width:0">
              <div style="font-weight:600;font-size:13.5px">${t.title}</div>
              <div class="muted-sm truncate" style="margin-top:2px">${sub}</div>
            </div>
          </div>
          ${status}
        </div>
      `;
    }).join('');

    renderDailyChart(d.daily_usage_30d || []);

    const rows = d.usage_by_member || [];
    $('memberUsageBody').innerHTML = rows.length
      ? rows.map(m => `
        <tr class="clickable-row" onclick="jumpUsageForMember('${esc(m.user_id)}')">
          <td><strong>${esc(m.display_name)}</strong></td>
          <td class="col-r num">${m.requests}</td>
          <td class="col-r num muted">${m.prompt_tokens} / ${m.output_tokens}</td>
          <td class="col-r num"><strong>${fmtUSD(m.estimated_usd, 4)}</strong></td>
        </tr>
      `).join('')
      : '<tr><td colspan="4" class="muted" style="text-align:center;padding:28px 0">本月暂无调用记录</td></tr>';
  } catch (e) {
    toast(e.message);
  }
}

function renderDailyChart(items) {
  const el = $('dailyChart');
  const w = 520, h = 152, padL = 6, padR = 6, padT = 14, padB = 24;
  const plotW = w - padL - padR, plotH = h - padT - padB;
  const grid = [0, 0.5, 1].map(f => {
    const y = (padT + plotH * f).toFixed(1);
    return `<line x1="${padL}" y1="${y}" x2="${w - padR}" y2="${y}" stroke="rgba(15,23,42,.08)" stroke-dasharray="3 4" />`;
  }).join('');

  if (!items.length) {
    el.innerHTML = `
      <svg class="chart-svg" viewBox="0 0 ${w} ${h}" role="img" aria-label="近 30 天暂无调用消耗">
        ${grid}
        <text x="${w / 2}" y="${padT + plotH / 2 + 4}" text-anchor="middle" fill="#9ca3af" font-size="12.5">近 30 天暂无调用消耗</text>
      </svg>`;
    return;
  }
  const maxVal = Math.max(...items.map(x => Number(x.estimated_usd || 0)), 0.0001);
  const slot = plotW / items.length;
  const barW = Math.max(4, Math.min(20, slot * 0.62));
  const bars = items.map((it, i) => {
    const v = Number(it.estimated_usd || 0);
    const bh = Math.max(2, (v / maxVal) * plotH);
    const x = (padL + i * slot + (slot - barW) / 2).toFixed(1);
    const y = (padT + plotH - bh).toFixed(1);
    const lbl = esc(String(it.day || '').slice(5));
    return `<rect x="${x}" y="${y}" width="${barW.toFixed(1)}" height="${bh.toFixed(1)}" rx="${Math.min(5, barW / 2).toFixed(1)}" fill="url(#barGrad)"><title>${lbl}: ${fmtUSD(v, 4)} (${it.requests || 0} 次)</title></rect>`;
  }).join('');
  const firstLbl = esc(String(items[0].day || '').slice(5));
  const lastLbl = esc(String(items[items.length - 1].day || '').slice(5));
  el.innerHTML = `
    <svg class="chart-svg" viewBox="0 0 ${w} ${h}" role="img" aria-label="近 30 天估算消耗柱状图">
      <defs>
        <linearGradient id="barGrad" x1="0" y1="0" x2="0" y2="1">
          <stop offset="0%" stop-color="#38bdf8"/>
          <stop offset="100%" stop-color="#0071e3"/>
        </linearGradient>
      </defs>
      ${grid}
      ${bars}
      <text x="${padL}" y="${h - 4}" fill="#9ca3af" font-size="11">${firstLbl}</text>
      <text x="${w - padR}" y="${h - 4}" text-anchor="end" fill="#9ca3af" font-size="11">${lastLbl}</text>
    </svg>`;
}

// --- 1b. Usage Analytics & Per-Model Details ---
function localDateInputValue(d) {
  const y = d.getFullYear();
  const m = String(d.getMonth() + 1).padStart(2, '0');
  const day = String(d.getDate()).padStart(2, '0');
  return `${y}-${m}-${day}`;
}

function fmtLocalDateTime(iso) {
  if (!iso) return '—';
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return String(iso).slice(0, 19).replace('T', ' ');
  const y = d.getFullYear();
  const m = String(d.getMonth() + 1).padStart(2, '0');
  const day = String(d.getDate()).padStart(2, '0');
  const hh = String(d.getHours()).padStart(2, '0');
  const mm = String(d.getMinutes()).padStart(2, '0');
  const ss = String(d.getSeconds()).padStart(2, '0');
  return `${y}-${m}-${day} ${hh}:${mm}:${ss}`;
}

function fmtInt(n) {
  return Number(n || 0).toLocaleString('en-US');
}

function usageKindBadge(kind) {
  switch (kind) {
    case 'image': return '<span class="badge warn">图像</span>';
    case 'tts': return '<span class="badge ok">语音</span>';
    case 'profile': return '<span class="badge">画像</span>';
    default: return '<span class="badge accent">对话</span>';
  }
}

function initUsageTab() {
  if (!state.usageInited) {
    state.usageInited = true;
    applyUsageRange('month');
    return;
  }
  loadUsageTab(state.usageOffset);
}

function setUsageRangeChipActive(range) {
  state.usageRange = range;
  document.querySelectorAll('#usgPresetBar .preset-chip').forEach(btn => {
    btn.classList.toggle('active', btn.dataset.range === range);
  });
}

function applyUsageRange(range) {
  setUsageRangeChipActive(range);
  const now = new Date();
  let from = '';
  let to = localDateInputValue(now);
  if (range === 'today') {
    from = to;
  } else if (range === 'yesterday') {
    const y = new Date(now.getFullYear(), now.getMonth(), now.getDate() - 1);
    from = localDateInputValue(y);
    to = from;
  } else if (range === '7d') {
    const d = new Date(now.getFullYear(), now.getMonth(), now.getDate() - 6);
    from = localDateInputValue(d);
  } else if (range === 'month') {
    const d = new Date(now.getFullYear(), now.getMonth(), 1);
    from = localDateInputValue(d);
  } else if (range === '30d') {
    const d = new Date(now.getFullYear(), now.getMonth(), now.getDate() - 29);
    from = localDateInputValue(d);
  } else if (range === 'all') {
    from = '';
    to = '';
  }
  $('usgFrom').value = from;
  $('usgTo').value = to;
  loadUsageTab(0);
}

function onUsageDateManual() {
  setUsageRangeChipActive('');
  loadUsageTab(0);
}

function resetUsageFilters() {
  $('usgUser').value = '';
  $('usgModel').value = '';
  $('usgKind').value = '';
  $('usgQuery').value = '';
  applyUsageRange('month');
}

function buildUsageQueryString(includePaging = true) {
  const params = new URLSearchParams();
  const from = $('usgFrom').value.trim();
  const to = $('usgTo').value.trim();
  const uid = $('usgUser').value;
  const model = $('usgModel').value;
  const kind = $('usgKind').value;
  const q = $('usgQuery').value.trim();
  params.set('tz_offset_min', String(-new Date().getTimezoneOffset()));
  if (from) params.set('from', from);
  if (to) params.set('to', to);
  if (uid) params.set('user_id', uid);
  if (model) params.set('model', model);
  if (kind) params.set('kind', kind);
  if (q) params.set('q', q);
  if (includePaging) {
    params.set('limit', String(state.usageLimit));
    params.set('offset', String(state.usageOffset));
  }
  return params.toString();
}

function jumpUsageForMember(uid) {
  state.usageInited = true;
  switchTab('usage');
  setTimeout(() => {
    if ($('usgUser')) $('usgUser').value = uid;
    applyUsageRange('month');
  }, 50);
}

function filterUsageByModel(model) {
  $('usgModel').value = ($('usgModel').value === model) ? '' : model;
  loadUsageTab(0);
}

function filterUsageByUser(uid) {
  $('usgUser').value = ($('usgUser').value === uid) ? '' : uid;
  loadUsageTab(0);
}

function jumpUsageConversation(convId) {
  if (!convId) return;
  switchTab('records');
  setTimeout(() => loadMessages(convId), 180);
}

function pageUsageLogs(dir) {
  const next = state.usageOffset + dir * state.usageLimit;
  if (next < 0 || next >= state.usageTotal) return;
  loadUsageTab(next);
}

function exportUsageCSV() {
  const qs = buildUsageQueryString(false);
  window.location.href = '/admin/api/usage/export.csv?' + qs;
}

async function loadUsageTab(offset = 0) {
  state.usageOffset = Math.max(0, offset);
  try {
    const d = await api('/admin/api/usage?' + buildUsageQueryString(true));
    state.usageTotal = Number(d.total_count || 0);

    // Sync user dropdown while preserving current selection
    const curUser = $('usgUser').value;
    const users = d.users || [];
    $('usgUser').innerHTML = '<option value="">全部成员</option>' +
      users.map(u => `<option value="${esc(u.id)}">${esc(u.display_name)}${u.disabled ? '（已禁用）' : ''}</option>`).join('');
    if (curUser) $('usgUser').value = curUser;

    // Sync model dropdown while preserving current selection
    const curModel = $('usgModel').value;
    const models = d.available_models || [];
    const modelOpts = curModel && !models.includes(curModel) ? [curModel, ...models] : models;
    $('usgModel').innerHTML = '<option value="">全部模型</option>' +
      modelOpts.map(m => `<option value="${esc(m)}">${esc(m)}</option>`).join('');
    if (curModel) $('usgModel').value = curModel;

    // 1. KPI cards
    const t = d.totals || {};
    const byModel = d.by_model || [];
    $('usageKpis').innerHTML = `
      <div class="card kpi-card">
        <div class="kpi-label">筛选期估算费用</div>
        <div class="kpi-value num">${fmtUSD(t.estimated_usd, 4)}</div>
        <div class="kpi-foot num">涉及 ${byModel.length} 个模型/类型</div>
      </div>
      <div class="card kpi-card">
        <div class="kpi-label">总调用次数</div>
        <div class="kpi-value num">${fmtInt(t.requests)}</div>
        <div class="kpi-foot num">${t.image_requests ? ('含图像生成 ' + fmtInt(t.image_requests) + ' 次') : '含对话/生图/语音/画像'}</div>
      </div>
      <div class="card kpi-card">
        <div class="kpi-label">Token 消耗（入 / 出）</div>
        <div class="kpi-value num" style="font-size:21px">${fmtInt(t.total_tokens)}</div>
        <div class="kpi-foot num">输入 ${fmtInt(t.prompt_tokens)} · 输出 ${fmtInt(t.output_tokens)}</div>
      </div>
      <div class="card kpi-card">
        <div class="kpi-label">云端语音合成</div>
        <div class="kpi-value num">${fmtInt(t.tts_chars)} <span class="muted" style="font-size:13px;font-weight:500">字</span></div>
        <div class="kpi-foot">统计口径与筛选条件同步</div>
      </div>`;

    // 2. Per-model breakdown
    const totalUsd = Number(t.estimated_usd || 0);
    const totalReq = Number(t.requests || 0);
    $('usgModelCount').textContent = `${byModel.length} 项`;
    $('usageByModelBody').innerHTML = byModel.length
      ? byModel.map(m => {
          const share = totalUsd > 0 ? Math.min(100, (Number(m.estimated_usd || 0) / totalUsd) * 100)
            : (totalReq > 0 ? Math.min(100, (Number(m.requests || 0) / totalReq) * 100) : 0);
          const consumeText = m.kind === 'tts'
            ? `${fmtInt(m.prompt_tokens)} 字符`
            : (m.kind === 'image' ? `${fmtInt(m.requests)} 张` : `${fmtInt(m.prompt_tokens)} / ${fmtInt(m.output_tokens)}`);
          return `
            <tr class="clickable-row" onclick="filterUsageByModel('${esc(m.model)}')" title="点击筛选该模型明细">
              <td>
                <div class="mono" style="font-weight:600;font-size:12.5px">${esc(m.model)}</div>
                ${m.provider_name ? `<div class="muted-sm">${esc(m.provider_name)}</div>` : ''}
              </td>
              <td>${usageKindBadge(m.kind)}</td>
              <td class="col-r num">${fmtInt(m.requests)}</td>
              <td class="col-r num muted">${consumeText}</td>
              <td class="col-r num">
                <div><strong>${fmtUSD(m.estimated_usd, 4)}</strong> <span class="muted-sm">(${share.toFixed(0)}%)</span></div>
                <div class="share-bar"><i style="width:${share.toFixed(1)}%"></i></div>
              </td>
            </tr>`;
        }).join('')
      : '<tr><td colspan="5" class="muted" style="text-align:center;padding:24px">当前筛选条件下暂无模型消耗记录</td></tr>';

    // 3. By user
    const byUser = d.by_user || [];
    $('usageByUserBody').innerHTML = byUser.length
      ? byUser.map(u => `
        <tr class="clickable-row" onclick="filterUsageByUser('${esc(u.user_id)}')" title="点击筛选该成员明细">
          <td><strong>${esc(u.display_name)}</strong></td>
          <td class="col-r num">${fmtInt(u.requests)}</td>
          <td class="col-r num muted">${fmtInt(u.prompt_tokens)} / ${fmtInt(u.output_tokens)}</td>
          <td class="col-r num"><strong>${fmtUSD(u.estimated_usd, 4)}</strong></td>
        </tr>`).join('')
      : '<tr><td colspan="4" class="muted" style="text-align:center;padding:18px">暂无数据</td></tr>';

    // 4. By day (reverse chronological for easy reading)
    const byDay = (d.by_day || []).slice().reverse();
    $('usageByDayBody').innerHTML = byDay.length
      ? byDay.map(day => `
        <tr>
          <td class="num"><strong>${esc(day.day)}</strong></td>
          <td class="col-r num">${fmtInt(day.requests)}</td>
          <td class="col-r num muted">${fmtInt(day.prompt_tokens)} / ${fmtInt(day.output_tokens)}</td>
          <td class="col-r num"><strong>${fmtUSD(day.estimated_usd, 4)}</strong></td>
        </tr>`).join('')
      : '<tr><td colspan="4" class="muted" style="text-align:center;padding:18px">暂无按日数据</td></tr>';

    // 5. Paginated detailed logs
    const items = d.items || [];
    $('usageLogMeta').textContent = `共 ${fmtInt(state.usageTotal)} 条记录`;
    $('usageLogBody').innerHTML = items.length
      ? items.map(it => {
          const ioText = it.kind === 'tts'
            ? `${fmtInt(it.prompt_tokens)} 字符`
            : (it.kind === 'image' ? '1 张图' : `${fmtInt(it.prompt_tokens)} / ${fmtInt(it.output_tokens)}`);
          const convCell = it.conversation_id
            ? `<button class="ghost sm" style="padding:2px 6px;height:auto" onclick="jumpUsageConversation('${esc(it.conversation_id)}')">${esc((it.conversation_title || '查看会话').slice(0, 18))}</button>`
            : '<span class="muted-sm">—</span>';
          return `
            <tr>
              <td class="num" style="white-space:nowrap">${esc(fmtLocalDateTime(it.created_at))}</td>
              <td><strong>${esc(it.user_display_name)}</strong></td>
              <td>${usageKindBadge(it.kind)}</td>
              <td>
                <div class="mono" style="font-size:12.5px">${esc(it.model)}</div>
                ${it.provider_name ? `<div class="muted-sm">${esc(it.provider_name)}</div>` : ''}
              </td>
              <td class="col-r num muted" style="white-space:nowrap">${ioText}</td>
              <td class="col-r num"><strong>${fmtUSD(it.estimated_usd, 5)}</strong></td>
              <td>${convCell}</td>
            </tr>`;
        }).join('')
      : '<tr><td colspan="7" class="muted" style="text-align:center;padding:24px">暂无匹配的调用明细</td></tr>';

    const curPage = Math.floor(state.usageOffset / state.usageLimit) + 1;
    const totalPages = Math.max(1, Math.ceil(state.usageTotal / state.usageLimit));
    $('usagePageInfo').textContent = `第 ${curPage} / ${totalPages} 页 · 每页 ${state.usageLimit} 条`;
    $('usgPrevBtn').disabled = state.usageOffset <= 0;
    $('usgNextBtn').disabled = state.usageOffset + state.usageLimit >= state.usageTotal;
  } catch (e) {
    toast('加载用量明细失败：' + e.message);
  }
}

// --- 2. Unified Models & Routing ---
async function loadModelsView() {
  await Promise.all([loadProviders(), loadSettingsCache(false)]);
  updateProxyChip();
  renderProviders();
}

async function loadProviders() {
  try {
    const d = await api('/admin/api/providers');
    state.providers = (d.items || []).map(p => ({ ...p, kind: p.kind || 'chat', model_prices: p.model_prices || {}, extra: p.extra || {} }));
    renderProviders();
  } catch (e) {
    toast(e.message);
  }
}

function updateProxyChip() {
  const u = (state.settings && state.settings.http_proxy_url || '').trim();
  $('proxyChipText').textContent = u ? '出站代理：已启用' : '出站代理：直连';
  $('proxyChipBtn').title = u || '当前直连上游或跟随系统环境变量';
}

function switchProviderKind(kind) {
  state.kind = kind;
  renderProviders();
}

function togglePlayground(force) {
  if (state.kind === 'chat') return;
  state.playgroundOpen[state.kind] = typeof force === 'boolean' ? force : !state.playgroundOpen[state.kind];
  renderPlaygrounds();
}

function renderPlaygrounds() {
  const showBtn = state.kind === 'tts' || state.kind === 'image';
  $('playgroundToggleBtn').classList.toggle('hidden', !showBtn);
  $('playgroundToggleBtn').textContent = state.kind === 'tts' ? '在线试听' : '在线试画';
  $('ttsPlayground').classList.toggle('hidden', !(state.kind === 'tts' && state.playgroundOpen.tts));
  $('imagePlayground').classList.toggle('hidden', !(state.kind === 'image' && state.playgroundOpen.image));
}

function renderProviders() {
  const meta = KIND_META[state.kind];
  $('addProviderLabel').textContent = meta.addLabel;
  document.querySelectorAll('[data-kind]').forEach(b => b.classList.toggle('active', b.dataset.kind === state.kind));
  ['chat', 'tts', 'image'].forEach(k => {
    $('cnt-' + k).textContent = state.providers.filter(p => p.kind === k).length;
  });

  const list = state.providers.filter(p => p.kind === state.kind);
  const enabled = list.filter(p => p.enabled);
  const hasLegacyTts = state.kind === 'tts' && state.settings && state.settings.has_legacy_tts;
  $('legacyTtsBanner').classList.toggle('hidden', !hasLegacyTts);
  renderPlaygrounds();

  const bar = $('routeChainBar');
  if (enabled.length > 0) {
    bar.classList.remove('hidden');
    bar.innerHTML = '<span>容灾顺序</span>' + enabled.map((p, i) =>
      `<span class="route-step"><b>#${i + 1}</b> ${esc(p.name)}</span>`
    ).join('<span class="muted-sm">→</span>');
  } else {
    bar.classList.add('hidden');
  }

  const wrap = $('providerList');
  if (!list.length) {
    wrap.innerHTML = `
      <div class="empty-state">
        <h3>${meta.emptyTitle}</h3>
        <p>${meta.emptyDesc}</p>
        <button class="pri" onclick="openProviderDrawer(null, '${state.kind}')">${meta.addLabel}</button>
      </div>`;
    return;
  }

  wrap.innerHTML = list.map((p, idx) => renderProviderCard(p, idx, list.length, meta)).join('');
}

function formatPriceCell(val, fallback, isOverride) {
  const n = isOverride ? val : fallback;
  const cls = Number(n || 0) === 0 ? 'free' : (isOverride ? '' : 'inherited');
  const suffix = isOverride ? '' : ' <span class="muted-sm">默认</span>';
  return `<span class="price-tag num ${cls}">${fmtUnitPrice(n)}</span>${suffix}`;
}

function renderProviderCard(p, idx, total, meta) {
  const isTop = p.enabled && idx === 0;
  const models = (p.models && p.models.length) ? p.models : [p.default_model];
  const prices = p.model_prices || {};
  const ex = p.extra || {};

  let headCols = '';
  if (p.kind === 'chat') headCols = '<th>模型队列</th><th class="col-r">输入 / 1M</th><th class="col-r">输出 / 1M</th><th class="col-r" style="width:68px"></th>';
  else if (p.kind === 'tts') headCols = '<th>模型队列</th><th class="col-r">费用 / 1M 字符</th><th class="col-r" style="width:68px"></th>';
  else headCols = '<th>模型队列</th><th class="col-r">费用 / 张</th><th class="col-r" style="width:68px"></th>';

  const bodyRows = models.map((m, mi) => {
    const mp = prices[m] || {};
    let priceCols = '';
    if (p.kind === 'chat') {
      priceCols = `
        <td class="col-r">${formatPriceCell(mp.input_per_m, p.input_price_per_m, mp.input_per_m !== undefined && mp.input_per_m !== null)}</td>
        <td class="col-r">${formatPriceCell(mp.output_per_m, p.output_price_per_m, mp.output_per_m !== undefined && mp.output_per_m !== null)}</td>`;
    } else if (p.kind === 'tts') {
      priceCols = `<td class="col-r">${formatPriceCell(mp.per_m_chars, p.input_price_per_m, mp.per_m_chars !== undefined && mp.per_m_chars !== null)}</td>`;
    } else {
      priceCols = `<td class="col-r">${formatPriceCell(mp.per_image, p.input_price_per_m, mp.per_image !== undefined && mp.per_image !== null)}</td>`;
    }
    const priTag = mi === 0 ? '<span class="badge accent" style="height:19px;font-size:10.5px">主模型</span>' : `<span class="muted-sm num">备${mi}</span>`;
    return `
      <tr>
        <td><div class="row-nowrap">${priTag}<span class="mono">${esc(m)}</span></div></td>
        ${priceCols}
        <td class="col-r"><button class="ghost sm" style="height:24px;padding:0 8px" onclick="testProvider(${jsStr(p.id)}, ${jsStr(m)})">${meta.testLabel}</button></td>
      </tr>`;
  }).join('');

  const metaBits = [
    p.protocol === 'gemini' ? 'Gemini 原生' : 'OpenAI 兼容',
    esc(p.base_url)
  ];
  if (p.kind === 'tts') {
    metaBits.push(`音色 ${esc(ex.voice || (p.protocol === 'gemini' ? 'Kore' : 'alloy'))}`);
    metaBits.push(`格式 ${esc(ex.response_format || 'mp3')}`);
    if (ex.speed && Number(ex.speed) !== 1) metaBits.push(`语速 ${esc(ex.speed)}×`);
  } else if (p.kind === 'image') {
    if (ex.api_mode && ex.api_mode !== 'auto') metaBits.push(esc(ex.api_mode));
    metaBits.push(`默认 ${esc(ex.default_size || '1024x1024')}`);
    if (ex.default_quality) metaBits.push(`画质 ${esc(ex.default_quality)}`);
  } else {
    if (p.supports_audio) metaBits.push('音视频');
    if (p.supports_web_search && p.protocol === 'gemini') metaBits.push('原生搜索');
  }

  const keyPills = (p.key_health || []).length
    ? p.key_health.map(kh => `<span class="key-pill ${kh.healthy ? '' : 'cool'}" title="${esc(kh.last_reason || '健康')}">${esc(kh.masked)}${kh.healthy ? '' : ` · 冷却 ${kh.cooldown_seconds}s`}</span>`).join('')
    : '<span class="muted-sm">无密钥（本地免鉴权）</span>';

  return `
    <article class="pcard ${isTop ? 'primary' : ''} ${p.enabled ? '' : 'disabled'}">
      <div class="pcard-top">
        <div class="pcard-id">
          <span class="rank-num num ${isTop ? 'top' : ''}">${p.enabled ? '#' + (idx + 1) : '停'}</span>
          <div style="min-width:0">
            <div class="row" style="gap:8px">
              <span class="pcard-name">${esc(p.name)}</span>
              ${isTop ? '<span class="badge accent">首选主通道</span>' : ''}
              ${p.cooling_keys > 0 ? `<span class="badge danger">${p.cooling_keys} Key 冷却中</span>` : ''}
            </div>
            <div class="pcard-meta">${metaBits.map(b => `<span class="truncate" style="max-width:320px">${b}</span>`).join('')}</div>
          </div>
        </div>
        <div class="row-nowrap" style="gap:4px">
          <button class="icon-btn" title="上移优先级" ${idx === 0 ? 'disabled' : ''} onclick="moveProvider('${esc(p.id)}', -1)">
            <svg class="ic ic-sm" viewBox="0 0 24 24"><path d="m18 15-6-6-6 6"/></svg>
          </button>
          <button class="icon-btn" title="下移优先级" ${idx === total - 1 ? 'disabled' : ''} onclick="moveProvider('${esc(p.id)}', 1)">
            <svg class="ic ic-sm" viewBox="0 0 24 24"><path d="m6 9 6 6 6-6"/></svg>
          </button>
          <label class="switch sm" style="margin-left:6px" title="${p.enabled ? '停用通道' : '启用通道'}">
            <input type="checkbox" ${p.enabled ? 'checked' : ''} onchange="toggleProvider('${esc(p.id)}', this.checked)" />
            <span class="switch-track"></span>
          </label>
        </div>
      </div>

      <div class="model-mini-wrap">
        <table class="model-mini">
          <thead><tr>${headCols}</tr></thead>
          <tbody>${bodyRows}</tbody>
        </table>
      </div>

      <div class="pcard-foot">
        <div class="key-pills">${keyPills}</div>
        <div class="row" style="gap:6px">
          ${p.cooling_keys > 0 ? `<button class="sm" onclick="clearCooldown('${esc(p.id)}')">重置冷却</button>` : ''}
          ${!isTop ? `<button class="sm" onclick="activateProvider('${esc(p.id)}')">设为主通道</button>` : ''}
          <button class="sm" onclick="openProviderDrawer('${esc(p.id)}')">编辑与定价</button>
          <button class="sm danger" onclick="deleteProvider(${jsStr(p.id)}, ${jsStr(p.name)})">删除</button>
        </div>
      </div>
      <div id="ptest-${esc(p.id)}" class="inline-result hidden"></div>
    </article>`;
}

async function moveProvider(id, delta) {
  const list = state.providers.filter(p => p.kind === state.kind).map(p => p.id);
  const idx = list.indexOf(id);
  const next = idx + delta;
  if (idx < 0 || next < 0 || next >= list.length) return;
  [list[idx], list[next]] = [list[next], list[idx]];
  await api('/admin/api/providers/reorder', { method: 'POST', body: JSON.stringify({ ordered_ids: list }) });
  toast('优先级已更新');
  loadProviders();
}

async function activateProvider(id) {
  await api('/admin/api/providers/' + encodeURIComponent(id) + '/activate', { method: 'POST' });
  toast('已置顶为首选主通道');
  loadProviders();
}

async function toggleProvider(id, enabled) {
  await api('/admin/api/providers/' + encodeURIComponent(id) + '/toggle', { method: 'POST', body: JSON.stringify({ enabled }) });
  toast(enabled ? '通道已启用' : '通道已停用');
  loadProviders();
}

async function clearCooldown(id) {
  await api('/admin/api/providers/' + encodeURIComponent(id) + '/clear-cooldown', { method: 'POST' });
  toast('已重置冷却状态');
  loadProviders();
}

async function deleteProvider(id, name) {
  if (!confirm(`确定删除供应商「${name}」吗？该操作不可恢复。`)) return;
  await api('/admin/api/providers/' + encodeURIComponent(id), { method: 'DELETE' });
  toast('已删除供应商');
  loadProviders();
}

async function testProvider(id, model) {
  const box = $('ptest-' + id);
  if (!box) return;
  box.className = 'inline-result';
  box.textContent = `正在测试 ${model}…`;
  try {
    const r = await api('/admin/api/providers/' + encodeURIComponent(id) + '/test', {
      method: 'POST',
      body: JSON.stringify({ model })
    });
    renderTestOutput(box, r, model);
  } catch (e) {
    box.className = 'inline-result err';
    box.textContent = '测试失败：' + e.message;
  }
}

function renderTestOutput(box, r, fallbackModel) {
  if (!r.ok) {
    box.className = 'inline-result err';
    box.textContent = `失败：${r.error || '未知错误'}`;
    return;
  }
  box.className = 'inline-result ok';
  const model = esc(r.model || fallbackModel || '');
  const ms = r.latency_ms != null ? `${r.latency_ms} ms` : '';
  const cost = r.cost_usd > 0 ? ` · 约 ${fmtUSD(r.cost_usd, 4)}` : '';
  if (r.audio_base64) {
    const src = `data:${esc(r.mime_type || 'audio/mpeg')};base64,${r.audio_base64}`;
    box.innerHTML = `<div class="between"><span><strong>合成成功</strong> · <span class="mono">${model}</span>（${esc(r.voice || '')}）</span><span class="muted-sm num">${ms}${cost}</span></div><audio controls autoplay src="${src}"></audio>`;
  } else if (r.image_base64) {
    const src = `data:${esc(r.mime_type || 'image/png')};base64,${r.image_base64}`;
    box.innerHTML = `<div class="between"><span><strong>出图成功</strong> · <span class="mono">${model}</span>（${esc(r.api_mode || '')}）</span><span class="muted-sm num">${ms}${cost}</span></div><img class="preview-thumb" src="${src}" alt="测试生成图" onclick="openLightbox(this.src)" />`;
  } else {
    box.innerHTML = `<div class="between"><span><strong>连接正常</strong> · <span class="mono">${model}</span>：${esc(r.reply || 'OK')}</span><span class="muted-sm num">${ms}</span></div>`;
  }
}

async function runTTSPlayground() {
  const btn = $('pgTtsBtn'), out = $('pgTtsOut');
  btn.disabled = true;
  out.className = 'playground-output inline-result';
  out.textContent = '正在调用语音合成链路…';
  try {
    const r = await api('/admin/api/tts/preview', {
      method: 'POST',
      body: JSON.stringify({ text: $('pgTtsText').value, voice: $('pgTtsVoice').value.trim() })
    });
    renderTestOutput(out, r);
  } catch (e) {
    out.className = 'playground-output inline-result err';
    out.textContent = e.message;
  } finally {
    btn.disabled = false;
  }
}

function onPgRefFileChanged(input) {
  const file = input && input.files && input.files[0];
  if (!file) { clearPgRefImage(); return; }
  if (file.size > 12 * 1024 * 1024) {
    toast('参考图片不能超过 12MB');
    clearPgRefImage();
    return;
  }
  const reader = new FileReader();
  reader.onload = () => {
    state.pgRefImageDataUrl = String(reader.result || '');
    $('pgRefThumb').src = state.pgRefImageDataUrl;
    $('pgRefName').textContent = file.name;
    $('pgRefPreview').classList.remove('hidden');
  };
  reader.readAsDataURL(file);
}

function clearPgRefImage() {
  state.pgRefImageDataUrl = '';
  if ($('pgImgRefFile')) $('pgImgRefFile').value = '';
  if ($('pgRefPreview')) $('pgRefPreview').classList.add('hidden');
}

async function runImagePlayground() {
  const prompt = $('pgImgPrompt').value.trim();
  if (!prompt) { toast('请先输入画面描述或改图指令'); return; }
  const btn = $('pgImgBtn'), out = $('pgImgOut');
  const hasRef = !!state.pgRefImageDataUrl;
  btn.disabled = true;
  out.className = 'playground-output inline-result';
  out.textContent = hasRef ? '正在基于参考原图编辑，通常需要 8–30 秒…' : '正在绘制图片，通常需要 5–25 秒…';
  try {
    const body = { prompt, size: $('pgImgSize').value };
    if (hasRef) body.reference_images = [state.pgRefImageDataUrl];
    const r = await api('/admin/api/image/preview', {
      method: 'POST',
      body: JSON.stringify(body)
    });
    if (!r.ok) {
      out.className = 'playground-output inline-result err';
      out.textContent = '出图失败：' + (r.error || '未知错误');
    } else {
      const src = `data:${esc(r.mime_type || 'image/png')};base64,${r.image_base64}`;
      const modeTag = r.edit_mode ? '<span class="badge ok">原图改图</span>' : '<span class="badge accent">纯文生图</span>';
      out.className = 'playground-output inline-result ok';
      out.innerHTML = `
        <div class="between">
          <span class="row">${modeTag}<strong>${esc(r.provider)}</strong> · <span class="mono">${esc(r.model)}</span>（${esc(r.api_mode)}）</span>
          <span class="muted-sm num">${r.latency_ms} ms · ${fmtUSD(r.cost_usd, 4)}</span>
        </div>
        <img class="playground-img" style="margin-top:10px" src="${src}" alt="预览图" onclick="openLightbox(this.src)" />`;
    }
  } catch (e) {
    out.className = 'playground-output inline-result err';
    out.textContent = e.message;
  } finally {
    btn.disabled = false;
  }
}

async function migrateLegacyTTS() {
  try {
    await api('/admin/api/providers/migrate-legacy-tts', { method: 'POST' });
    toast('已迁移为独立 TTS 通道');
    await loadSettingsCache(true);
    await loadProviders();
  } catch (e) {
    toast(e.message);
  }
}

// --- Provider Slide-over Drawer ---
function openProviderDrawer(editId = null, forcedKind = null) {
  const existing = editId ? state.providers.find(p => p.id === editId) : null;
  const kind = existing ? existing.kind : (forcedKind || state.kind);
  const meta = KIND_META[kind];

  $('provId').value = existing ? existing.id : '';
  $('provKind').value = kind;
  $('drawerTitle').textContent = existing ? `编辑${meta.label}供应商` : meta.addLabel;
  $('priceUnitHint').textContent = meta.priceHint;
  $('draftTestBtn').textContent = meta.draftTestLabel;
  $('draftTestBox').classList.add('hidden');
  $('fetchedBox').classList.add('hidden');
  state.fetchedModels = [];

  // Copy endpoint helper when adding or switching capabilities
  const copySel = $('copyFromSelect');
  const others = state.providers.filter(p => !existing || p.id !== existing.id);
  if (others.length) {
    copySel.classList.remove('hidden');
    copySel.innerHTML = '<option value="">从已有通道复制地址…</option>' + others.map(p =>
      `<option value="${esc(p.id)}">${esc(p.name)}（${KIND_META[p.kind].label}）</option>`
    ).join('');
  } else {
    copySel.classList.add('hidden');
  }

  $('presetList').innerHTML = (PRESETS[kind] || []).map((pr, i) =>
    `<button type="button" class="preset-chip" onclick="applyPreset('${kind}', ${i})">${esc(pr.name)}</button>`
  ).join('');

  $('provName').value = existing ? existing.name : '';
  $('provProto').value = existing ? existing.protocol : (kind === 'chat' ? 'gemini' : 'openai');
  $('provUrl').value = existing ? existing.base_url : '';
  $('provKeys').value = '';
  $('provKeyMode').value = 'preserve';
  $('provKeyModeRow').classList.toggle('hidden', !existing);
  $('provKeyStatus').textContent = existing
    ? (existing.key_count > 0 ? `当前已保存 ${existing.key_count} 个 Key，留空保持不变` : '当前未保存 Key（免鉴权）')
    : '每行一个 Key，限流/失效自动轮换冷却';

  $('provEnabled').checked = existing ? !!existing.enabled : true;
  $('provActive').checked = existing ? false : state.providers.filter(p => p.kind === kind).length === 0;
  $('provAudio').checked = existing ? !!existing.supports_audio : true;
  $('provSearch').checked = existing ? !!existing.supports_web_search : true;

  const ex = (existing && existing.extra) || {};
  $('ttsVoice').value = ex.voice || ($('provProto').value === 'gemini' ? 'Kore' : 'alloy');
  $('ttsFormat').value = ex.response_format || 'mp3';
  $('ttsSpeed').value = ex.speed || 1.0;
  $('imgApiMode').value = ex.api_mode || 'auto';
  $('imgSize').value = ex.default_size || '1024x1024';
  $('imgQuality').value = ex.default_quality || '';

  $('extraChatSec').classList.toggle('hidden', kind !== 'chat');
  $('extraTtsSec').classList.toggle('hidden', kind !== 'tts');
  $('extraImageSec').classList.toggle('hidden', kind !== 'image');

  renderDefaultPriceInputs(kind, existing);
  const models = existing ? (existing.models || []) : [];
  const pmap = (existing && existing.model_prices) || {};
  state.drawerModels = models.map(m => ({
    id: m,
    input_per_m: pmap[m] && pmap[m].input_per_m != null ? String(pmap[m].input_per_m) : '',
    output_per_m: pmap[m] && pmap[m].output_per_m != null ? String(pmap[m].output_per_m) : '',
    per_m_chars: pmap[m] && pmap[m].per_m_chars != null ? String(pmap[m].per_m_chars) : '',
    per_image: pmap[m] && pmap[m].per_image != null ? String(pmap[m].per_image) : ''
  }));
  renderVoiceSuggestions();
  renderDrawerModels();
  $('provDrawerMask').classList.remove('hidden');
}

function closeProviderDrawer() {
  $('provDrawerMask').classList.add('hidden');
}

function renderDefaultPriceInputs(kind, existing) {
  const prio = existing ? (existing.priority || 1) : (state.providers.filter(p => p.kind === kind).length + 1);
  const inVal = existing ? (existing.input_price_per_m ?? 0) : (kind === 'chat' ? 0.30 : kind === 'tts' ? 15.0 : 0.04);
  const outVal = existing ? (existing.output_price_per_m ?? 0) : 2.50;
  if (kind === 'chat') {
    $('defaultPriceRow').innerHTML = `
      <div class="field"><label for="provPriority">通道优先级</label><input id="provPriority" class="sm num" type="number" min="1" value="${prio}" /></div>
      <div class="field"><label for="provInPrice">默认输入价 ($/1M)</label><input id="provInPrice" class="sm num" type="number" min="0" step="0.001" value="${inVal}" oninput="renderDrawerModels()" /></div>
      <div class="field"><label for="provOutPrice">默认输出价 ($/1M)</label><input id="provOutPrice" class="sm num" type="number" min="0" step="0.001" value="${outVal}" oninput="renderDrawerModels()" /></div>`;
  } else {
    const lbl = kind === 'tts' ? '默认单价 ($/1M 字符)' : '默认单价 ($/张)';
    const step = kind === 'tts' ? '0.01' : '0.001';
    $('defaultPriceRow').innerHTML = `
      <div class="field"><label for="provPriority">通道优先级</label><input id="provPriority" class="sm num" type="number" min="1" value="${prio}" /></div>
      <div class="field"><label for="provInPrice">${lbl}</label><input id="provInPrice" class="sm num" type="number" min="0" step="${step}" value="${inVal}" oninput="renderDrawerModels()" /></div>
      <input type="hidden" id="provOutPrice" value="0" />`;
  }
}

function onProtocolChanged() {
  renderVoiceSuggestions();
}

function renderVoiceSuggestions() {
  const proto = $('provProto').value === 'gemini' ? 'gemini' : 'openai';
  $('ttsVoiceChips').innerHTML = (VOICE_SUGGESTIONS[proto] || []).map(v =>
    `<button type="button" class="preset-chip mono" style="font-size:11px" onclick="$('ttsVoice').value='${esc(v)}'">${esc(v)}</button>`
  ).join('');
}

function copyEndpointFrom(id) {
  const src = state.providers.find(p => p.id === id);
  if (!src) return;
  $('provProto').value = src.protocol;
  $('provUrl').value = src.base_url;
  if (!$('provName').value.trim()) $('provName').value = src.name;
  renderVoiceSuggestions();
  toast(`已复制「${src.name}」的协议与地址（出于安全请粘贴 API Key）`);
}

function applyPreset(kind, index) {
  const pr = (PRESETS[kind] || [])[index];
  if (!pr) return;
  $('provName').value = pr.name;
  $('provProto').value = pr.protocol;
  $('provUrl').value = pr.url;
  $('provInPrice').value = pr.inP ?? 0;
  if ($('provOutPrice')) $('provOutPrice').value = pr.outP ?? 0;
  if (kind === 'chat') {
    $('provAudio').checked = !!pr.audio;
    $('provSearch').checked = !!pr.search;
  } else if (kind === 'tts' && pr.extra) {
    $('ttsVoice').value = pr.extra.voice || '';
    $('ttsFormat').value = pr.extra.response_format || 'mp3';
    $('ttsSpeed').value = pr.extra.speed || 1.0;
  } else if (kind === 'image' && pr.extra) {
    $('imgApiMode').value = pr.extra.api_mode || 'auto';
    $('imgSize').value = pr.extra.default_size || '1024x1024';
    $('imgQuality').value = pr.extra.default_quality || '';
  }
  const pmap = pr.prices || {};
  state.drawerModels = (pr.models || []).map(m => ({
    id: m,
    input_per_m: pmap[m] && pmap[m].input_per_m != null ? String(pmap[m].input_per_m) : '',
    output_per_m: pmap[m] && pmap[m].output_per_m != null ? String(pmap[m].output_per_m) : '',
    per_m_chars: pmap[m] && pmap[m].per_m_chars != null ? String(pmap[m].per_m_chars) : '',
    per_image: pmap[m] && pmap[m].per_image != null ? String(pmap[m].per_image) : ''
  }));
  renderVoiceSuggestions();
  renderDrawerModels();
}

function renderDrawerModels() {
  const kind = $('provKind').value;
  const defIn = $('provInPrice') ? $('provInPrice').value : '0';
  const defOut = $('provOutPrice') ? $('provOutPrice').value : '0';
  const head = $('modelRowsHead');
  const body = $('modelRowsBody');

  if (kind === 'chat') {
    head.innerHTML = '<tr><th style="width:42px">#</th><th>模型 ID</th><th class="price-col">输入 ($/1M)</th><th class="price-col">输出 ($/1M)</th><th class="act-col">操作</th></tr>';
  } else if (kind === 'tts') {
    head.innerHTML = '<tr><th style="width:42px">#</th><th>模型 ID</th><th class="price-col">费用 ($/1M字)</th><th class="act-col">操作</th></tr>';
  } else {
    head.innerHTML = '<tr><th style="width:42px">#</th><th>模型 ID</th><th class="price-col">费用 ($/张)</th><th class="act-col">操作</th></tr>';
  }

  if (!state.drawerModels.length) {
    const cols = kind === 'chat' ? 5 : 4;
    body.innerHTML = `<tr><td colspan="${cols}" class="muted-sm" style="text-align:center;padding:16px">点击上方预设、拉取远端模型或在下方手动添加</td></tr>`;
    return;
  }

  body.innerHTML = state.drawerModels.map((row, i) => {
    const rank = i === 0 ? '<span class="badge accent" style="height:20px;padding:0 6px;font-size:10.5px">主</span>' : `<span class="muted-sm num" style="padding-left:6px">${i + 1}</span>`;
    let pInputs = '';
    if (kind === 'chat') {
      pInputs = `
        <td><input class="sm num" type="number" min="0" step="0.001" value="${esc(row.input_per_m)}" placeholder="默认 ${esc(defIn)}" oninput="setDrawerModelField(${i}, 'input_per_m', this.value)" /></td>
        <td><input class="sm num" type="number" min="0" step="0.001" value="${esc(row.output_per_m)}" placeholder="默认 ${esc(defOut)}" oninput="setDrawerModelField(${i}, 'output_per_m', this.value)" /></td>`;
    } else if (kind === 'tts') {
      pInputs = `<td><input class="sm num" type="number" min="0" step="0.01" value="${esc(row.per_m_chars)}" placeholder="默认 ${esc(defIn)}" oninput="setDrawerModelField(${i}, 'per_m_chars', this.value)" /></td>`;
    } else {
      pInputs = `<td><input class="sm num" type="number" min="0" step="0.001" value="${esc(row.per_image)}" placeholder="默认 ${esc(defIn)}" oninput="setDrawerModelField(${i}, 'per_image', this.value)" /></td>`;
    }
    return `
      <tr>
        <td>${rank}</td>
        <td><input class="sm mono" value="${esc(row.id)}" oninput="setDrawerModelField(${i}, 'id', this.value.trim())" /></td>
        ${pInputs}
        <td class="act-col">
          <button type="button" class="icon-btn" title="上移" ${i === 0 ? 'disabled' : ''} onclick="moveDrawerModel(${i}, -1)"><svg class="ic ic-sm" viewBox="0 0 24 24"><path d="m18 15-6-6-6 6"/></svg></button>
          <button type="button" class="icon-btn" title="下移" ${i === state.drawerModels.length - 1 ? 'disabled' : ''} onclick="moveDrawerModel(${i}, 1)"><svg class="ic ic-sm" viewBox="0 0 24 24"><path d="m6 9 6 6 6-6"/></svg></button>
          <button type="button" class="icon-btn" title="测试此模型" onclick="testDraftProvider(${jsStr(row.id)})"><svg class="ic ic-sm" viewBox="0 0 24 24"><polygon points="6 4 20 12 6 20 6 4"/></svg></button>
          <button type="button" class="icon-btn danger-ic" title="移除" onclick="removeDrawerModel(${i})"><svg class="ic ic-sm" viewBox="0 0 24 24"><path d="M18 6 6 18"/><path d="m6 6 12 12"/></svg></button>
        </td>
      </tr>`;
  }).join('');
}

function setDrawerModelField(idx, field, val) {
  if (!state.drawerModels[idx]) return;
  state.drawerModels[idx][field] = val;
}

function moveDrawerModel(idx, delta) {
  const next = idx + delta;
  if (next < 0 || next >= state.drawerModels.length) return;
  [state.drawerModels[idx], state.drawerModels[next]] = [state.drawerModels[next], state.drawerModels[idx]];
  renderDrawerModels();
}

function removeDrawerModel(idx) {
  state.drawerModels.splice(idx, 1);
  renderDrawerModels();
  renderFetchedSelect();
}

function addModelFromInput() {
  const raw = $('addModelInput').value.trim();
  if (!raw) return;
  for (const part of raw.split(/[\n,]/)) {
    const id = part.trim();
    if (id && !state.drawerModels.some(m => m.id === id)) {
      state.drawerModels.push({ id, input_per_m: '', output_per_m: '', per_m_chars: '', per_image: '' });
    }
  }
  $('addModelInput').value = '';
  renderDrawerModels();
  renderFetchedSelect();
}

async function fetchModelsInDrawer() {
  const baseURL = $('provUrl').value.trim();
  if (!baseURL) { toast('请先填写 Base URL'); return; }
  const btn = $('fetchModelsBtn');
  btn.disabled = true;
  btn.textContent = '拉取中…';
  try {
    const d = await api('/admin/api/providers/fetch-models', {
      method: 'POST',
      body: JSON.stringify({
        id: $('provId').value,
        protocol: $('provProto').value,
        base_url: baseURL,
        api_key: $('provKeys').value
      })
    });
    state.fetchedModels = d.models || [];
    $('fetchedDatalist').innerHTML = state.fetchedModels.map(m => `<option value="${esc(m)}"></option>`).join('');
    $('fetchedFilter').value = '';
    $('fetchedBox').classList.remove('hidden');
    renderFetchedSelect();
    toast(`已拉取 ${state.fetchedModels.length} 个模型`);
  } catch (e) {
    toast(e.message);
  } finally {
    btn.disabled = false;
    btn.textContent = '拉取远端模型';
  }
}

function renderFetchedSelect() {
  if ($('fetchedBox').classList.contains('hidden')) return;
  const sel = $('fetchedSelect');
  const prev = sel.value;
  const kw = $('fetchedFilter').value.trim().toLowerCase();
  const filtered = state.fetchedModels.filter(m => !kw || m.toLowerCase().includes(kw));
  const pickedSet = new Set(state.drawerModels.map(x => x.id));
  const headText = filtered.length
    ? `请选择模型（${filtered.length}${kw ? ' / ' + state.fetchedModels.length : ''} 个）…`
    : '无匹配模型';
  sel.innerHTML = `<option value="">${esc(headText)}</option>` + filtered.map(m =>
    `<option value="${esc(m)}">${pickedSet.has(m) ? '✓ ' : ''}${esc(m)}</option>`
  ).join('');
  if (prev && filtered.includes(prev)) sel.value = prev;
}

function addSelectedFetchedModel() {
  const sel = $('fetchedSelect');
  const id = (sel.value || '').trim();
  if (!id) { toast('请先从下拉框选择一个模型'); return; }
  if (state.drawerModels.some(x => x.id === id)) {
    toast('该模型已在队列中');
    return;
  }
  state.drawerModels.push({ id, input_per_m: '', output_per_m: '', per_m_chars: '', per_image: '' });
  sel.value = '';
  renderDrawerModels();
  renderFetchedSelect();
}

function collectDrawerExtra(kind) {
  if (kind === 'tts') {
    return {
      voice: $('ttsVoice').value.trim(),
      response_format: $('ttsFormat').value,
      speed: Number($('ttsSpeed').value || 1.0)
    };
  }
  if (kind === 'image') {
    return {
      api_mode: $('imgApiMode').value,
      default_size: $('imgSize').value,
      default_quality: $('imgQuality').value
    };
  }
  return {};
}

function collectDrawerPayload() {
  const kind = $('provKind').value;
  const models = [];
  const modelPrices = {};
  const parseOpt = s => {
    const t = String(s ?? '').trim();
    if (t === '') return undefined;
    const n = Number(t);
    return Number.isFinite(n) && n >= 0 ? n : undefined;
  };
  for (const row of state.drawerModels) {
    const id = (row.id || '').trim();
    if (!id || models.includes(id)) continue;
    models.push(id);
    const mp = {};
    if (kind === 'chat') {
      const i = parseOpt(row.input_per_m);
      const o = parseOpt(row.output_per_m);
      if (i !== undefined) mp.input_per_m = i;
      if (o !== undefined) mp.output_per_m = o;
    } else if (kind === 'tts') {
      const c = parseOpt(row.per_m_chars);
      if (c !== undefined) mp.per_m_chars = c;
    } else {
      const g = parseOpt(row.per_image);
      if (g !== undefined) mp.per_image = g;
    }
    if (Object.keys(mp).length > 0) modelPrices[id] = mp;
  }
  return {
    id: $('provId').value.trim(),
    kind,
    name: $('provName').value.trim(),
    protocol: $('provProto').value,
    base_url: $('provUrl').value.trim(),
    api_key: $('provKeys').value,
    key_mode: $('provId').value ? $('provKeyMode').value : 'replace',
    models,
    default_model: models[0] || '',
    model_prices: modelPrices,
    extra: collectDrawerExtra(kind),
    priority: Number($('provPriority').value || 1),
    input_price_per_m: Number($('provInPrice').value || 0),
    output_price_per_m: Number(($('provOutPrice') && $('provOutPrice').value) || 0),
    supports_audio: $('provAudio').checked,
    supports_video: $('provAudio').checked,
    supports_web_search: $('provSearch').checked,
    enabled: $('provEnabled').checked,
    is_active: $('provActive').checked
  };
}

async function testDraftProvider(specificModel = null) {
  const payload = collectDrawerPayload();
  const model = specificModel || payload.default_model;
  if (!payload.base_url || !model) {
    toast('请先填写 Base URL 并至少添加一个模型');
    return;
  }
  const box = $('draftTestBox');
  box.className = 'inline-result';
  box.textContent = `正在测试 ${model}…`;
  try {
    const r = await api('/admin/api/providers/test-draft', {
      method: 'POST',
      body: JSON.stringify({
        id: payload.id,
        kind: payload.kind,
        protocol: payload.protocol,
        base_url: payload.base_url,
        api_key: payload.api_key,
        default_model: model,
        extra: payload.extra
      })
    });
    renderTestOutput(box, r, model);
  } catch (e) {
    box.className = 'inline-result err';
    box.textContent = e.message;
  }
}

async function saveProvider() {
  // Flush pending input text if user forgot to click "添加模型"
  if ($('addModelInput').value.trim()) addModelFromInput();
  const payload = collectDrawerPayload();
  if (!payload.name || !payload.base_url || !payload.models.length) {
    toast('请填写名称、Base URL 和至少一个模型 ID');
    return;
  }
  try {
    await api('/admin/api/providers', { method: 'POST', body: JSON.stringify(payload) });
    closeProviderDrawer();
    toast('通道配置已保存');
    state.kind = payload.kind;
    loadProviders();
  } catch (e) {
    toast(e.message);
  }
}

// --- Proxy Dialog ---
async function openProxyDialog() {
  await loadSettingsCache(false);
  $('proxyUrlInput').value = (state.settings && state.settings.http_proxy_url) || '';
  $('proxyDialogMask').classList.remove('hidden');
}
function closeProxyDialog() { $('proxyDialogMask').classList.add('hidden'); }
async function saveProxyDialog() {
  const url = $('proxyUrlInput').value.trim();
  await api('/admin/api/settings', { method: 'PUT', body: JSON.stringify({ http_proxy_url: url }) });
  if (state.settings) state.settings.http_proxy_url = url;
  updateProxyChip();
  closeProxyDialog();
  toast(url ? '出站代理已更新' : '已切换为直连');
}

// --- Lightbox ---
function openLightbox(src) {
  $('lightboxImg').src = src;
  $('lightboxDownload').href = src;
  $('lightboxMask').classList.remove('hidden');
}
function closeLightbox() { $('lightboxMask').classList.add('hidden'); }

// --- 3, 4, 5. Settings (Prompts / Tools / Budget) ---
async function loadSettingsCache(populate) {
  if (!state.settings || populate) {
    state.settings = await api('/admin/api/settings');
  }
  const s = state.settings;
  if (!s) return;
  $('setSysPrompt').value = s.system_prompt || '';
  $('setVoicePrompt').value = s.voice_call_prompt || '';
  $('setWindow').value = s.history_window ?? 12;
  $('setMaxVid').value = s.max_video_seconds ?? 20;

  $('flagImageGen').checked = s.tool_image_gen_enabled !== false;
  $('flagWeather').checked = !!s.tool_weather_enabled;
  $('flagFX').checked = !!s.tool_fx_rate_enabled;
  $('flagSearch').checked = !!s.tool_web_search_enabled;
  $('flagWebpage').checked = !!s.tool_webpage_reader_enabled;
  $('flagAutoMem').checked = !!s.tool_memory_auto_save_enabled;
  $('flag12306').checked = !!s.tool_cn_12306_client_enabled;
  $('flagBusDash').checked = !!s.tool_bus_dashboard_enabled;
  $('flagCNTransit').checked = !!s.tool_cn_transit_enabled;

  $('stTavily').textContent = s.has_tavily_key ? '· 已配置' : '';
  $('stBrave').textContent = s.has_brave_key ? '· 已配置' : '';
  $('stAmap').textContent = s.has_amap_web_api_key ? '· 已配置' : '';
  $('stTransitRtKey').textContent = s.has_transit_realtime_api_key ? '· 已配置' : '';
  $('setSearxng').value = s.search_searxng_url || '';
  $('setAmap').value = '';
  $('setTavily').value = '';
  $('setBrave').value = '';
  $('setTransitCity').value = s.transit_default_city || '';
  $('setTransitRtUrl').value = s.transit_realtime_api_url || '';
  $('setTransitRtKey').value = '';

  $('setDaySoft').value = s.daily_budget_soft_usd ?? 0.35;
  $('setDayHard').value = s.daily_budget_hard_usd ?? 0.60;
  $('setMonSoft').value = s.monthly_budget_soft_usd ?? 7.0;
  $('setMonHard').value = s.monthly_budget_hard_usd ?? 8.5;
}

function resetPrompt(which) {
  if (!state.settings) return;
  if (which === 'sys') $('setSysPrompt').value = state.settings.default_system_prompt || '';
  else $('setVoicePrompt').value = state.settings.default_voice_call_prompt || '';
  toast('已填入默认提示词，点击「保存更改」生效');
}

async function savePromptsSection() {
  await api('/admin/api/settings', {
    method: 'PUT',
    body: JSON.stringify({
      system_prompt: $('setSysPrompt').value,
      voice_call_prompt: $('setVoicePrompt').value,
      history_window: Number($('setWindow').value || 12),
      max_video_seconds: Number($('setMaxVid').value || 20)
    })
  });
  await loadSettingsCache(true);
  toast('提示词与对话参数已保存');
}

async function saveToolsSection() {
  await api('/admin/api/settings', {
    method: 'PUT',
    body: JSON.stringify({
      tool_image_gen_enabled: $('flagImageGen').checked,
      tool_weather_enabled: $('flagWeather').checked,
      tool_fx_rate_enabled: $('flagFX').checked,
      tool_web_search_enabled: $('flagSearch').checked,
      tool_webpage_reader_enabled: $('flagWebpage').checked,
      tool_memory_auto_save_enabled: $('flagAutoMem').checked,
      tool_cn_12306_client_enabled: $('flag12306').checked,
      tool_bus_dashboard_enabled: $('flagBusDash').checked,
      tool_cn_transit_enabled: $('flagCNTransit').checked,
      search_tavily_api_key: $('setTavily').value.trim(),
      search_brave_api_key: $('setBrave').value.trim(),
      search_searxng_url: $('setSearxng').value.trim(),
      amap_web_api_key: $('setAmap').value.trim(),
      transit_default_city: $('setTransitCity').value.trim(),
      transit_realtime_api_url: $('setTransitRtUrl').value.trim(),
      transit_realtime_api_key: $('setTransitRtKey').value.trim()
    })
  });
  await loadSettingsCache(true);
  toast('工具与数据源配置已保存');
}

async function loadBudgetView() {
  const [dash] = await Promise.all([api('/admin/api/dashboard'), loadSettingsCache(true)]);
  const b = dash.budget || {};
  const card = (title, used, soft, hard) => {
    const pct = hard > 0 ? Math.min(100, (used / hard) * 100) : 0;
    const cls = pct >= 95 ? 'danger' : pct >= 75 ? 'warn' : '';
    return `
      <div class="card kpi-card">
        <div class="between">
          <span class="kpi-label">${title}</span>
          <span class="muted-sm num">${hard > 0 ? pct.toFixed(0) + '%' : '不限'}</span>
        </div>
        <div class="kpi-value num">${fmtUSD(used, 3)}</div>
        <div class="kpi-foot num">软提醒 $${Number(soft || 0).toFixed(2)} · 硬熔断 ${hard > 0 ? '$' + Number(hard).toFixed(2) : '不限'}</div>
        <div class="meter ${cls}"><i style="width:${pct.toFixed(1)}%"></i></div>
      </div>`;
  };
  $('budgetLiveGrid').innerHTML =
    card('今日实时用量', b.daily_used_usd, b.daily_soft_usd, b.daily_hard_usd) +
    card('本月实时用量', b.monthly_used_usd, b.monthly_soft_usd, b.monthly_hard_usd);
}

async function saveBudgetSection() {
  await api('/admin/api/settings', {
    method: 'PUT',
    body: JSON.stringify({
      daily_budget_soft_usd: Number($('setDaySoft').value || 0),
      daily_budget_hard_usd: Number($('setDayHard').value || 0),
      monthly_budget_soft_usd: Number($('setMonSoft').value || 0),
      monthly_budget_hard_usd: Number($('setMonHard').value || 0)
    })
  });
  toast('预算阈值已保存');
  loadBudgetView();
}

// --- 6. Members, Devices & Invites ---
function onInvTargetChanged() {
  const isRelogin = !!$('invTarget').value;
  $('invName').classList.toggle('hidden', isRelogin);
  $('invRole').classList.toggle('hidden', isRelogin);
  $('createInvBtn').textContent = isRelogin ? '生成重登码' : '生成邀请码';
}

function buildPairShareText(inv) {
  const plain = String(inv.code || '').replace(/-/g, '');
  const pubUrl = ($('publicAppUrl') && $('publicAppUrl').value.trim()) || (state.settings && state.settings.public_app_url) || '';
  const cleanUrl = pubUrl.replace(/\/+$/, '');
  const title = inv.target_user_id
    ? `FamilyAgent 换机重登码（绑定原成员：${inv.target_user_name || inv.display_name_hint || ''}）`
    : `FamilyAgent 家庭邀请码${inv.display_name_hint ? '（' + inv.display_name_hint + '）' : ''}`;
  const lines = [title];
  if (cleanUrl) {
    lines.push(`服务器地址：${cleanUrl}`);
  }
  lines.push(`邀请码：${inv.code}（免横杠：${plain}）`);
  if (cleanUrl) {
    lines.push(`一键配对链接：familyagent://pair?server=${encodeURIComponent(cleanUrl)}&code=${encodeURIComponent(plain)}`);
  }
  lines.push('打开 FamilyAgent 配对页点击「粘贴识别」即可自动填入。');
  return lines.join('\n');
}

function renderNewInviteBanner(inv) {
  const plain = String(inv.code || '').replace(/-/g, '');
  const shareText = buildPairShareText(inv);
  const label = inv.target_user_id
    ? `换机重登码 · 绑定原成员「${esc(inv.target_user_name || inv.display_name_hint || '')}」（对话与收藏完整保留）`
    : '新成员邀请码';
  $('newInviteBox').innerHTML = `
    <div class="invite-banner">
      <div>
        <span class="muted-sm">${label}</span>
        <div class="invite-code">${esc(inv.code)}</div>
      </div>
      <div class="row">
        <span class="muted-sm">免横杠：<code>${esc(plain)}</code></span>
        <button class="sm" onclick="copyText(${jsStr(plain)}, '已复制 8 位邀请码')">复制 8 位码</button>
        <button class="sm pri" onclick="copyText(${jsStr(shareText)}, '已复制完整配对文案（手机可粘贴识别）')">复制配对文案</button>
      </div>
    </div>`;
}

async function copyText(text, okMsg) {
  try {
    await navigator.clipboard.writeText(text);
    toast(okMsg || '已复制');
  } catch {
    const ta = document.createElement('textarea');
    ta.value = text;
    document.body.appendChild(ta);
    ta.select();
    document.execCommand('copy');
    ta.remove();
    toast(okMsg || '已复制');
  }
}

async function savePublicAppUrl() {
  const val = $('publicAppUrl').value.trim().replace(/\/+$/, '');
  await api('/admin/api/settings', { method: 'PUT', body: JSON.stringify({ public_app_url: val }) });
  if (state.settings) state.settings.public_app_url = val;
  toast(val ? '手机访问地址已保存，生成邀请码时将自动附带一键链接' : '已清空手机访问地址');
}

async function loadMembersTab() {
  try {
    const [u, d, inv] = await Promise.all([
      api('/admin/api/users'),
      api('/admin/api/devices'),
      api('/admin/api/invites'),
      loadSettingsCache(false)
    ]);
    state.users = u.items || [];
    if ($('publicAppUrl')) {
      $('publicAppUrl').value = (state.settings && state.settings.public_app_url) || '';
    }
    const prevTarget = $('invTarget').value;
    $('invTarget').innerHTML = '<option value="">新建家庭成员</option>' +
      state.users.filter(x => !x.disabled).map(x =>
        `<option value="${esc(x.id)}">重登：${esc(x.display_name)}${x.is_primary_admin ? '（主管理员）' : ''}</option>`
      ).join('');
    if ([...$('invTarget').options].some(o => o.value === prevTarget)) $('invTarget').value = prevTarget;
    onInvTargetChanged();

    $('inviteBody').innerHTML = (inv.items || []).map(x => {
      const used = !!x.used_by;
      const roleTag = x.role === 'admin' ? '<span class="badge warn">管理员</span>' : '<span class="badge">成员</span>';
      const targetTag = x.target_user_id
        ? `<span class="badge accent">重登</span> ${esc(x.target_user_name || x.display_name_hint || x.target_user_id)}`
        : esc(x.display_name_hint || '新成员');
      const act = used
        ? '<span class="muted-sm">—</span>'
        : `<div class="row" style="justify-content:flex-end"><button class="sm" onclick="copyText(${jsStr(buildPairShareText(x))}, '已复制配对文案')">复制</button><button class="sm danger" onclick="revokeInvite(${jsStr(x.code)})">撤销</button></div>`;
      return `<tr><td><code>${esc(x.code)}</code></td><td>${targetTag}</td><td>${roleTag}</td><td>${used ? '<span class="badge">已使用</span>' : '<span class="badge ok">待使用</span>'}</td><td class="muted num">${esc(x.expires_at).slice(0, 16).replace('T', ' ')}</td><td class="col-r">${act}</td></tr>`;
    }).join('') || '<tr><td colspan="6" class="muted" style="text-align:center;padding:20px">暂无邀请码</td></tr>';

    $('userBody').innerHTML = state.users.map(x => {
      const isPrim = !!x.is_primary_admin;
      const isAdm = x.role === 'admin';
      const permCell = isPrim
        ? '<span class="badge ok">主管理员（全部权限）</span>'
        : `<div class="row" style="gap:10px">
            <select class="sm" style="width:104px" onchange="updateUserPerm(${jsStr(x.id)}, {role:this.value})">
              <option value="member" ${!isAdm ? 'selected' : ''}>普通成员</option>
              <option value="admin" ${isAdm ? 'selected' : ''}>管理员</option>
            </select>
            <label class="row-nowrap muted-sm" style="gap:5px;cursor:pointer">
              <input type="checkbox" style="width:15px;height:15px" ${(isAdm || x.can_invite) ? 'checked' : ''} ${isAdm ? 'disabled' : ''} onchange="updateUserPerm(${jsStr(x.id)}, {can_invite:this.checked})" />可拉人
            </label>
            <label class="row-nowrap muted-sm" style="gap:5px;cursor:pointer">
              <input type="checkbox" style="width:15px;height:15px" ${(isAdm || x.can_edit_family) ? 'checked' : ''} ${isAdm ? 'disabled' : ''} onchange="updateUserPerm(${jsStr(x.id)}, {can_edit_family:this.checked})" />可改共享
            </label>
          </div>`;
      const reloginBtn = !x.disabled ? `<button class="sm" onclick="createReloginInvite(${jsStr(x.id)})">重登码</button>` : '';
      const mergeBtn = state.users.length > 1 ? `<button class="sm" onclick="openMergeDialog(${jsStr(x.id)})">合并</button>` : '';
      const act = isPrim
        ? `<div class="row" style="justify-content:flex-end">${reloginBtn}${mergeBtn}</div>`
        : `<div class="row" style="justify-content:flex-end">${reloginBtn}${mergeBtn}<button class="sm" onclick="toggleUser(${jsStr(x.id)}, ${!x.disabled})">${x.disabled ? '启用' : '禁用'}</button><button class="sm danger" onclick="deleteUser(${jsStr(x.id)}, ${jsStr(x.display_name)})">删除</button></div>`;
      return `<tr><td><strong>${esc(x.display_name)}</strong>${x.username ? `<div class="muted-sm">${esc(x.username)}</div>` : ''}</td><td>${permCell}</td><td>${x.disabled ? '<span class="badge danger">已禁用</span>' : '<span class="badge ok">正常</span>'}</td><td class="col-r">${act}</td></tr>`;
    }).join('');

    $('deviceBody').innerHTML = (d.items || []).map(x => `
      <tr>
        <td><strong>${esc(x.device_name)}</strong><div class="muted-sm mono">${esc(x.id)}</div></td>
        <td>${esc(x.user_display_name)}</td>
        <td class="muted num">${esc(x.last_ip || '—')} · ${esc(x.last_seen_at).slice(0, 16).replace('T', ' ')}${x.revoked_at ? ' <span class="badge danger" style="margin-left:4px">已吊销</span>' : ''}</td>
        <td class="col-r">
          <div class="row" style="justify-content:flex-end">
            ${x.revoked_at ? '' : `<button class="sm" onclick="revokeDev(${jsStr(x.id)})">吊销</button>`}
            <button class="sm danger" onclick="deleteDev(${jsStr(x.id)}, ${jsStr(x.device_name)})">删除</button>
          </div>
        </td>
      </tr>`).join('') || '<tr><td colspan="4" class="muted" style="text-align:center;padding:20px">暂无绑定设备</td></tr>';
  } catch (e) { toast(e.message); }
}

async function createInvite() {
  try {
    const targetUserId = $('invTarget').value;
    const inv = await api('/admin/api/invites', {
      method: 'POST',
      body: JSON.stringify({
        display_name_hint: targetUserId ? '' : $('invName').value.trim(),
        role: $('invRole').value,
        target_user_id: targetUserId,
        ttl_minutes: Number($('invTtl').value || 10)
      })
    });
    renderNewInviteBanner(inv);
    $('invName').value = '';
    loadMembersTab();
  } catch (e) { toast(e.message); }
}

async function createReloginInvite(userId) {
  try {
    const inv = await api('/admin/api/invites', {
      method: 'POST',
      body: JSON.stringify({
        target_user_id: userId,
        ttl_minutes: Number($('invTtl').value || 10)
      })
    });
    renderNewInviteBanner(inv);
    $('newInviteBox').scrollIntoView({ behavior: 'smooth', block: 'center' });
    toast('已生成换机重登码');
    loadMembersTab();
  } catch (e) { toast(e.message); }
}

function openMergeDialog(sourceId) {
  const src = state.users.find(u => u.id === sourceId);
  if (!src) return;
  const targets = state.users.filter(u => u.id !== sourceId);
  if (!targets.length) { toast('没有其他可合并的目标成员'); return; }
  $('mergeSourceId').value = sourceId;
  $('mergeSourceHint').innerHTML = `源成员：<strong>${esc(src.display_name)}</strong>${src.is_primary_admin ? '（主管理员，仅迁移数据不删除账号）' : ''}`;
  $('mergeTargetSelect').innerHTML = targets.map(u =>
    `<option value="${esc(u.id)}">${esc(u.display_name)}${u.is_primary_admin ? '（主管理员）' : ''}${u.disabled ? '（已禁用）' : ''}</option>`
  ).join('');
  $('mergeDeleteWrap').classList.toggle('hidden', !!src.is_primary_admin);
  $('mergeDeleteSource').checked = !src.is_primary_admin;
  $('mergeDialogMask').classList.remove('hidden');
}

function closeMergeDialog() { $('mergeDialogMask').classList.add('hidden'); }

async function confirmMergeUser() {
  const srcId = $('mergeSourceId').value;
  const dstId = $('mergeTargetSelect').value;
  const src = state.users.find(u => u.id === srcId);
  const delSrc = !!(src && !src.is_primary_admin && $('mergeDeleteSource').checked);
  if (!srcId || !dstId) return;
  try {
    const r = await api('/admin/api/users/' + encodeURIComponent(srcId) + '/merge', {
      method: 'POST',
      body: JSON.stringify({ target_user_id: dstId, delete_source: delSrc })
    });
    closeMergeDialog();
    toast(`已迁移 ${r.conversations} 个会话、${r.favorites} 条公交收藏${r.source_deleted ? '，并删除原成员' : ''}`);
    loadMembersTab();
  } catch (e) { toast(e.message); }
}

async function deleteUser(id, name) {
  if (!confirm(`确定彻底删除成员「${name}」吗？\n\n此操作将永久清除该成员的全部对话记录、个人画像、公交收藏与绑定设备且不可恢复。\n若想保留记录，请先使用「合并」迁移或点「禁用」。`)) return;
  try {
    await api('/admin/api/users/' + encodeURIComponent(id), { method: 'DELETE' });
    toast(`已彻底删除成员「${name}」`);
    loadMembersTab();
  } catch (e) { toast(e.message); }
}

async function updateUserPerm(id, patch) {
  try {
    await api('/admin/api/users/' + encodeURIComponent(id) + '/permissions', { method: 'PATCH', body: JSON.stringify(patch) });
    toast('成员权限已更新');
  } catch (e) { toast(e.message); }
  loadMembersTab();
}
async function revokeInvite(code) {
  await api('/admin/api/invites/' + encodeURIComponent(code), { method: 'DELETE' });
  toast('邀请码已撤销');
  loadMembersTab();
}
async function toggleUser(id, disabled) {
  try {
    await api('/admin/api/users/' + encodeURIComponent(id) + '/toggle', { method: 'POST', body: JSON.stringify({ disabled }) });
    toast(disabled ? '已禁用成员' : '已启用成员');
  } catch (e) { toast(e.message); }
  loadMembersTab();
}
async function revokeDev(id) {
  await api('/admin/api/devices/' + encodeURIComponent(id) + '/revoke', { method: 'POST' });
  toast('设备已吊销');
  loadMembersTab();
}
async function deleteDev(id, name) {
  if (!confirm(`确定删除设备「${name}」吗？若该设备仍在登录状态将立即失效。`)) return;
  try {
    await api('/admin/api/devices/' + encodeURIComponent(id), { method: 'DELETE' });
    toast('设备已删除');
    loadMembersTab();
  } catch (e) { toast(e.message); }
}

// --- 7. Shared Memories & Trips ---
function switchFamilySub(sub) {
  state.famSub = sub;
  document.querySelectorAll('[data-fam]').forEach(b => b.classList.toggle('active', b.dataset.fam === sub));
  $('fam-mem').classList.toggle('hidden', sub !== 'mem');
  $('fam-trip').classList.toggle('hidden', sub !== 'trip');
}

async function loadFamilyTab() {
  const [mems, trips] = await Promise.all([api('/admin/api/memories'), api('/admin/api/trips')]);
  const catMap = { place: '地点', preference: '偏好', note: '备忘' };
  $('memBody').innerHTML = (mems.items || []).map(m =>
    `<tr><td><strong>${esc(m.title)}</strong></td><td><span class="badge">${catMap[m.category] || esc(m.category)}</span></td><td>${esc(m.content)}</td><td class="col-r"><button class="sm danger" onclick="delMemory('${esc(m.id)}')">删除</button></td></tr>`
  ).join('') || '<tr><td colspan="4" class="muted" style="text-align:center;padding:24px">暂无共享记忆</td></tr>';
  $('tripBody').innerHTML = (trips.items || []).map(t =>
    `<tr><td class="num">${esc(t.trip_date)}</td><td><strong>${esc(t.title)}</strong><div class="muted-sm">${esc(t.origin)} → ${esc(t.destination)} ${esc(t.train_or_flight)}</div></td><td class="muted">${esc(t.passenger_note)} ${esc(t.details)}</td><td class="col-r"><button class="sm danger" onclick="delTrip('${esc(t.id)}')">删除</button></td></tr>`
  ).join('') || '<tr><td colspan="4" class="muted" style="text-align:center;padding:24px">暂无共享行程</td></tr>';
}
async function saveMemory() {
  if (!$('memTitle').value.trim()) { toast('请输入标题'); return; }
  await api('/admin/api/memories', { method: 'POST', body: JSON.stringify({ category: $('memCat').value, region: 'ALL', title: $('memTitle').value.trim(), content: $('memContent').value.trim() }) });
  $('memTitle').value = ''; $('memContent').value = '';
  toast('已添加共享记忆');
  loadFamilyTab();
}
async function delMemory(id) { await api('/admin/api/memories/' + encodeURIComponent(id), { method: 'DELETE' }); toast('已删除'); loadFamilyTab(); }
async function saveTrip() {
  if (!$('tripTitle').value.trim() || !$('tripDate').value) { toast('请输入标题与日期'); return; }
  await api('/admin/api/trips', { method: 'POST', body: JSON.stringify({ title: $('tripTitle').value.trim(), trip_date: $('tripDate').value, origin: $('tripOrigin').value.trim(), destination: $('tripDest').value.trim(), train_or_flight: $('tripCode').value.trim(), details: $('tripNote').value.trim() }) });
  $('tripTitle').value = ''; $('tripNote').value = '';
  toast('已添加共享行程');
  loadFamilyTab();
}
async function delTrip(id) { await api('/admin/api/trips/' + encodeURIComponent(id), { method: 'DELETE' }); toast('已删除'); loadFamilyTab(); }

// --- 8. Conversation Archive ---
async function initRecordsTab() {
  if (!state.users.length) {
    try { state.users = (await api('/admin/api/users')).items || []; } catch {}
  }
  const sel = $('recUserFilter');
  const cur = sel.value;
  sel.innerHTML = '<option value="">全部成员</option>' + state.users.map(u => `<option value="${esc(u.id)}">${esc(u.display_name)}</option>`).join('');
  sel.value = cur;
  loadConversations();
}

async function loadConversations() {
  const qs = new URLSearchParams();
  if ($('recUserFilter').value) qs.set('user_id', $('recUserFilter').value);
  if ($('recKeyword').value.trim()) qs.set('q', $('recKeyword').value.trim());
  const d = await api('/admin/api/conversations?' + qs.toString());
  state.conversations = d.items || [];
  $('convList').innerHTML = state.conversations.map(c => `
    <div class="conv-item ${c.id === state.selectedConvId ? 'active' : ''}" onclick="loadMessages('${esc(c.id)}')">
      <div class="between" style="gap:6px">
        <strong class="truncate" style="font-size:13px">${esc(c.title || '新对话')}</strong>
        ${c.user_deleted ? '<span class="badge warn" style="height:18px;font-size:10px;padding:0 6px">已删</span>' : ''}
      </div>
      <div class="muted-sm num" style="margin-top:2px">${esc(c.user_display_name)} · ${c.message_count} 条</div>
    </div>`).join('') || '<div class="muted" style="padding:18px;text-align:center">暂无归档会话</div>';
}

function renderMessageMedia(raw) {
  if (!raw || raw === '[]' || raw === 'null') return '';
  try {
    const arr = JSON.parse(raw);
    if (!Array.isArray(arr) || !arr.length) return '';
    const imgs = arr.filter(x => x && (x.kind === 'generated_image' || x.kind === 'user_image') && x.id);
    const others = arr.filter(x => !x || (x.kind !== 'generated_image' && x.kind !== 'user_image'));
    let html = '';
    if (imgs.length) {
      html += '<div class="msg-gen-grid">' + imgs.map(im => {
        const src = '/admin/api/generated/' + encodeURIComponent(im.id);
        const alt = im.kind === 'user_image' ? (im.filename || '用户原图') : (im.prompt || 'AI 生成图片');
        return `<img class="msg-gen-img" src="${src}" alt="${esc(alt)}" title="${esc(im.model || alt)}" onclick="openLightbox(this.src)" />`;
      }).join('') + '</div>';
    }
    if (others.length) {
      html += `<div class="muted-sm" style="margin-top:6px">附件：${others.map(o => esc(o.filename || o.mime_type || '文件')).join(' · ')}</div>`;
    }
    return html;
  } catch {
    return '';
  }
}

async function loadMessages(id) {
  state.selectedConvId = id;
  document.querySelectorAll('.conv-item').forEach(el => el.classList.toggle('active', el.getAttribute('onclick').includes(id)));
  const conv = state.conversations.find(c => c.id === id);
  const d = await api('/admin/api/conversations/' + encodeURIComponent(id) + '/messages');
  const head = conv ? `
    <div class="between" style="padding-bottom:12px;margin-bottom:12px;border-bottom:1px solid var(--line);flex-wrap:wrap">
      <div>
        <strong>${esc(conv.title)}</strong>
        <span class="muted-sm" style="margin-left:8px">${esc(conv.user_display_name)}</span>
        ${conv.user_deleted ? '<span class="badge warn" style="margin-left:6px">手机端已删</span>' : '<span class="badge ok" style="margin-left:6px">可见</span>'}
      </div>
      <div class="row">
        ${conv.user_deleted ? `<button class="sm pri" onclick="restoreConv('${esc(conv.id)}')">恢复到手机</button>` : ''}
        <button class="sm danger" onclick="hardDelConv('${esc(conv.id)}')">彻底删除</button>
      </div>
    </div>` : '';
  const body = (d.items || []).map(m => {
    const meta = [esc(m.model), m.prompt_tokens ? `${m.prompt_tokens}/${m.output_tokens} tok` : '', m.cost_usd ? fmtUSD(m.cost_usd, 5) : ''].filter(Boolean).join(' · ');
    const tools = m.tool_calls_json && m.tool_calls_json !== '[]'
      ? `<details style="margin-top:8px"><summary class="muted-sm" style="cursor:pointer">工具调用明细</summary><pre class="muted-sm mono">${esc(m.tool_calls_json)}</pre></details>`
      : '';
    return `<div class="msg-bubble ${esc(m.role)}"><div class="between"><strong>${m.role === 'user' ? '成员' : '助手'}</strong><span class="muted-sm num">${meta}</span></div>${renderMessageMedia(m.media_meta_json)}<pre>${esc(m.content)}</pre>${tools}</div>`;
  }).join('') || '<div class="muted">该会话暂无消息</div>';
  $('msgList').innerHTML = head + body;
}

async function restoreConv(id) {
  await api('/admin/api/conversations/' + encodeURIComponent(id) + '/restore', { method: 'POST' });
  toast('已恢复至手机列表');
  await loadConversations();
  await loadMessages(id);
}
async function hardDelConv(id) {
  if (!confirm('确定彻底删除该会话及全部消息吗？此操作不可恢复。')) return;
  await api('/admin/api/conversations/' + encodeURIComponent(id), { method: 'DELETE' });
  state.selectedConvId = '';
  $('msgList').innerHTML = '<div class="muted">该会话已彻底删除</div>';
  toast('已彻底删除');
  loadConversations();
}

function jumpMemberRecords(uid) {
  $('recUserFilter').value = uid;
  switchTab('records');
  setTimeout(() => { $('recUserFilter').value = uid; loadConversations(); }, 60);
}

// --- 9. Member Profiles ---
async function loadProfilesTab() {
  try {
    const d = await api('/admin/api/profiles');
    $('profAutoEnabled').checked = !!d.profile_auto_summary_enabled;
    $('profInterval').value = d.profile_summary_interval_msgs || 6;
    const list = d.items || [];
    if (!list.length) {
      $('profilesGrid').innerHTML = '<div class="card muted">暂无家庭成员</div>';
      return;
    }
    const tags = (arr, cls) => (arr && arr.length) ? arr.map(x => `<span class="badge ${cls}">${esc(x)}</span>`).join('') : '<span class="muted-sm">暂未提炼</span>';
    $('profilesGrid').innerHTML = list.map(p => `
    <div class="card stack">
      <div class="between">
        <div class="row"><strong>${esc(p.user_display_name)}</strong><span class="badge">${esc(p.user_role === 'admin' ? '管理员' : '成员')}</span></div>
        <span class="muted-sm num">${p.total_conversations} 会话 · ${p.total_user_messages} 提问</span>
      </div>
      <div class="field"><label>使用习惯</label><div class="row">${tags(p.habits, 'accent')}</div></div>
      <div class="field"><label>生活偏好</label><div class="row">${tags(p.preferences, 'ok')}</div></div>
      <div class="field"><label>近期关注</label><div class="row">${tags(p.recent_topics, 'warn')}</div></div>
      <div class="field"><label>综合摘要</label><textarea id="psum-${esc(p.user_id)}" style="min-height:76px">${esc(p.summary)}</textarea></div>
      <div class="field"><label>管理员置顶备注（不被 AI 覆盖）</label><textarea id="pnote-${esc(p.user_id)}" style="min-height:64px">${esc(p.manual_notes)}</textarea></div>
      <div class="setting-row">
        <span class="setting-title" style="font-size:13px">自动注入本人对话</span>
        <label class="switch sm"><input type="checkbox" id="pinj-${esc(p.user_id)}" ${p.auto_inject ? 'checked' : ''} /><span class="switch-track"></span></label>
      </div>
      <div class="between" style="padding-top:8px;border-top:1px solid var(--line)">
        <button id="psum-btn-${esc(p.user_id)}" class="sm pri" onclick="summarizeProfile('${esc(p.user_id)}')">AI 立即总结</button>
        <div class="row">
          <button class="sm" onclick="saveProfileManual('${esc(p.user_id)}')">保存备注</button>
          <button class="ghost sm" onclick="jumpMemberRecords('${esc(p.user_id)}')">查看归档</button>
        </div>
      </div>
    </div>`).join('');
  } catch (e) {
    $('profilesGrid').innerHTML = `<div class="card"><div class="inline-result err">加载成员画像失败：${esc(e.message)}</div></div>`;
    toast(e.message);
  }
}

async function saveProfileAutoRule() {
  await api('/admin/api/settings', { method: 'PUT', body: JSON.stringify({ profile_auto_summary_enabled: $('profAutoEnabled').checked, profile_summary_interval_msgs: Number($('profInterval').value || 6) }) });
  toast('自动总结规则已保存');
}
async function summarizeProfile(uid) {
  const btn = $('psum-btn-' + uid);
  if (btn) { btn.disabled = true; btn.textContent = '分析中…'; }
  try {
    await api('/admin/api/profiles/' + encodeURIComponent(uid) + '/summarize', { method: 'POST' });
    toast('成员画像已更新');
    await loadProfilesTab();
  } catch (e) {
    toast(e.message);
    if (btn) { btn.disabled = false; btn.textContent = 'AI 立即总结'; }
  }
}
async function saveProfileManual(uid) {
  await api('/admin/api/profiles/' + encodeURIComponent(uid), { method: 'PUT', body: JSON.stringify({ summary: $('psum-' + uid).value, manual_notes: $('pnote-' + uid).value, auto_inject: $('pinj-' + uid).checked }) });
  toast('备注已保存');
}

// --- 10. Security & Backup ---
async function exportBackup() {
  const res = await fetch('/admin/api/backup/export', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ passphrase: $('bakPass').value, include_env: $('bakIncEnv').checked }) });
  if (!res.ok) { toast('导出失败'); return; }
  const disp = res.headers.get('content-disposition') || '';
  const m = disp.match(/filename="([^"]+)"/);
  const blob = await res.blob();
  const a = document.createElement('a');
  a.href = URL.createObjectURL(blob);
  a.download = m ? m[1] : 'familyagent-backup.fabak';
  a.click();
  URL.revokeObjectURL(a.href);
  toast('热备份包已开始下载');
}
async function changePassword() {
  try {
    await api('/admin/api/password', { method: 'POST', body: JSON.stringify({ old_password: $('oldPwd').value, new_password: $('newPwd').value }) });
    $('oldPwd').value = ''; $('newPwd').value = '';
    toast('密码修改成功');
  } catch (e) { toast(e.message); }
}
async function setupTOTP() {
  const d = await api('/admin/api/totp/setup', { method: 'POST' });
  $('totpSecretOut').textContent = d.secret;
  $('totpSetupBox').classList.remove('hidden');
}
async function enableTOTP() {
  try {
    await api('/admin/api/totp/enable', { method: 'POST', body: JSON.stringify({ code: $('totpVerifyCode').value.trim() }) });
    $('totpSetupBox').classList.add('hidden');
    $('totpState').textContent = '两步验证状态：已开启';
    toast('2FA 已启用');
  } catch (e) { toast(e.message); }
}
async function disableTOTP() {
  await api('/admin/api/totp/disable', { method: 'POST' });
  $('totpState').textContent = '两步验证状态：未开启';
  toast('2FA 已关闭');
}

// --- 11. Update Center ---
function formatSimpleNotes(raw) {
  return esc(raw)
    .replace(/\*\*([^*]+)\*\*/g, '<strong>$1</strong>')
    .replace(/(https?:\/\/[^\s<]+)/g, '<a href="$1" target="_blank" rel="noopener noreferrer">$1</a>');
}

async function loadUpdateTab(force = false) {
  try {
    const d = await api('/admin/api/update/status' + (force ? '?force=1' : ''));
    $('updRepo').value = d.repo || 'kbkkb/FamilyAgent';
    $('updMirror').value = d.mirror_prefix || '';
    $('updAutoCheck').checked = !!d.auto_check_enabled;
    $('updCurrentBox').innerHTML = `
      <div class="row"><strong style="font-size:16px" class="num">${esc(d.current_server_version)}</strong><span class="badge">${esc(d.os)}/${esc(d.arch)}</span></div>
      <div class="muted-sm" style="margin-top:6px">Commit <code>${esc(d.current_commit)}</code> · ${esc(d.current_build_time)}</div>
      <div class="muted-sm" style="margin-top:6px">${d.has_rollback_backup ? '<span class="badge ok">存在可回滚备份</span>' : '暂无上一版本回滚备份'}</div>`;
    renderUpdateProgress(d.progress);
    const box = $('updLatestBox'), act = $('updActions');
    if (d.check_error) {
      box.innerHTML = `<span class="badge warn">检测提示</span><div style="margin-top:8px">${esc(d.check_error)}</div>`;
      act.innerHTML = d.has_rollback_backup ? '<button class="danger" onclick="rollbackServerUpdate()">回滚上一版本</button>' : '';
      return;
    }
    const r = d.release;
    if (!r) { box.textContent = '暂无发版信息'; act.innerHTML = ''; return; }
    const srvLine = r.server_asset ? `${esc(r.server_asset.name)} (${(r.server_asset.size / 1048576).toFixed(2)} MB)` : '无当前平台二进制';
    const appTagNote = r.app_latest_tag && r.app_latest_tag !== r.latest_tag ? `沿用 ${esc(r.app_latest_tag)} · ` : '';
    const appLine = r.app_asset ? `${esc(r.app_asset.name)} (${appTagNote}${(r.app_asset.size / 1048576).toFixed(2)} MB)` : '本版无 Android APK 更新';
    box.innerHTML = `
      <div class="between">
        <div class="row"><strong style="font-size:17px" class="num">${esc(r.latest_tag)}</strong>${r.server_has_update ? '<span class="badge ok">有可用更新</span>' : (r.server_ahead_of_remote ? '<span class="badge warn">本地版本高于远端发布</span>' : '<span class="badge accent">已是最新</span>')}</div>
        <a href="${esc(r.release_url)}" target="_blank" rel="noopener noreferrer" class="muted-sm">GitHub Release ↗</a>
      </div>
      <div class="muted-sm num" style="margin-top:6px">发布于 ${esc(r.published_at || '').slice(0, 19).replace('T', ' ')}${r.etag_hit ? ' · 304 缓存命中' : ''}</div>
      <div class="muted-sm" style="margin-top:8px">服务端：${srvLine}<br/>客户端：${appLine}</div>
      ${r.release_notes ? `<div class="release-notes">${formatSimpleNotes(r.release_notes)}</div>` : ''}`;
    let btns = '';
    if (r.server_has_update && r.server_asset) btns += `<button class="pri" onclick="applyServerUpdate('${esc(r.latest_tag)}')">更新并重启服务端</button>`;
    if (r.app_asset) btns += '<button onclick="preloadAppAPK()">预缓存手机 APK</button>';
    if (d.has_rollback_backup) btns += '<button class="danger" onclick="rollbackServerUpdate()">回滚上一版本</button>';
    act.innerHTML = btns;
  } catch (e) { toast(e.message); }
}

function renderUpdateProgress(p) {
  const wrap = $('updProgressWrap');
  if (!p || p.state === 'idle') { wrap.classList.add('hidden'); return; }
  wrap.classList.remove('hidden');
  $('updProgMsg').textContent = p.message || p.state;
  $('updProgPct').textContent = (p.percent || 0) + '%';
  $('updProgBar').style.width = (p.percent || 0) + '%';
}
function startProgressPoll() {
  stopProgressPoll();
  state.updPollTimer = setInterval(async () => {
    try { renderUpdateProgress((await api('/admin/api/update/status?progress_only=1')).progress); } catch {}
  }, 800);
}
function stopProgressPoll() { if (state.updPollTimer) { clearInterval(state.updPollTimer); state.updPollTimer = null; } }

async function saveUpdateConfig() {
  await api('/admin/api/update/config', { method: 'PUT', body: JSON.stringify({ repo: $('updRepo').value.trim(), mirror_prefix: $('updMirror').value.trim(), auto_check_enabled: $('updAutoCheck').checked }) });
  toast('更新源已保存');
  loadUpdateTab(true);
}
async function applyServerUpdate(tag) {
  if (!confirm(`确认升级服务端至 ${tag} 并自动重启？`)) return;
  startProgressPoll();
  try {
    const r = await api('/admin/api/update/server/apply', { method: 'POST' });
    stopProgressPoll();
    toast(r.message || '正在重启…');
    waitForServerBack();
  } catch (e) { stopProgressPoll(); toast(e.message); loadUpdateTab(false); }
}
async function rollbackServerUpdate() {
  if (!confirm('确认回滚至上一版本并重启？')) return;
  try {
    const r = await api('/admin/api/update/server/rollback', { method: 'POST' });
    toast(r.message || '正在回滚重启…');
    waitForServerBack();
  } catch (e) { toast(e.message); }
}
async function preloadAppAPK() {
  startProgressPoll();
  try {
    const r = await api('/admin/api/update/app/preload', { method: 'POST' });
    stopProgressPoll();
    toast(`${r.latest_tag} APK 已缓存（${(r.apk_size / 1048576).toFixed(2)} MB）`);
    loadUpdateTab(false);
  } catch (e) { stopProgressPoll(); toast(e.message); }
}
function waitForServerBack() {
  let tries = 0;
  const iv = setInterval(async () => {
    if (++tries > 30) { clearInterval(iv); toast('等待重启超时，请手动刷新'); return; }
    try { if ((await fetch('/healthz')).ok) { clearInterval(iv); location.reload(); } } catch {}
  }, 1200);
}

// --- Bootstrap ---
document.querySelectorAll('.nav-item').forEach(b => b.addEventListener('click', () => switchTab(b.dataset.tab)));
$('loginBtn').addEventListener('click', doLogin);
$('logoutBtn').addEventListener('click', doLogout);
['loginPass', 'loginTotp'].forEach(id => $(id).addEventListener('keydown', e => { if (e.key === 'Enter') doLogin(); }));
$('addModelInput').addEventListener('keydown', e => { if (e.key === 'Enter') { e.preventDefault(); addModelFromInput(); } });
$('recKeyword').addEventListener('keydown', e => { if (e.key === 'Enter') loadConversations(); });
document.addEventListener('keydown', e => {
  if (e.key === 'Escape') { closeLightbox(); closeProxyDialog(); closeMergeDialog(); closeProviderDrawer(); }
});

(async function init() {
  try { showApp(await api('/admin/api/me')); } catch { showLogin(); }
})();
