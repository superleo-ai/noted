"use strict";

(function () {
  const $ = (id) => document.getElementById(id);
  let me = null;          // the signed-in account, or null
  let mode = "login";     // auth dialog: "login" or "signup"
  let mcpURL = location.origin + "/mcp";
  let shownTokenID = "";  // the token whose setup snippets are on screen

  // ---- i18n (EN / ZH instant switch, zero reload) ----

  const ZH = {
    "skip": "跳到正文",
    "nav.mcp": "接入 MCP",
    "nav.features": "功能",
    "nav.selfhost": "自己部署",
    "nav.pricing": "开源与价格",
    "nav.account": "我的账号",
    "auth.login": "登录",
    "auth.signup": "注册",
    "auth.password": "密码",
    "btn.copy": "复制",
    "btn.copied": "已复制",
    "btn.cancel": "取消",
    "btn.revoke": "吊销",
    "hero.kicker": "开源自托管 · 原生 MCP · iPhone & Apple Watch",
    "hero.title": "专为 AI Agent 打造的<br>个人笔记与日程底座",
    "hero.lead": "单个 Go 程序、一个 SQLite 文件，管好笔记、日程、待办、项目、目标和法定调休闹钟。直接接入你正在用的 Antigravity、Claude Code、Codex、Cursor 或 Grok，实时同步到 iPhone 与手表。",
    "hero.cta.mcp": "一键接入 MCP",
    "hero.cta.selfhost": "免费自己部署",
    "hero.cta.signup": "注册账号",
    "hero.fine": "Apache-2.0 开源 · 零 AI 订阅加价 · Proposal 审批与一键撤销 · 随时完整导出",
    "ai.kicker": "原生 Streamable HTTP & stdio MCP",
    "ai.title": "直接用你已有的 AI，<br>不收额外 AI 订阅费",
    "ai.lead": "Noted 内置原子批量 MCP 工具。在终端或桌面跟 Antigravity、Claude Code、Codex、Cursor、Grok 说一句话，它就能查你真实排期，批量建项目、排日程、设工作日闹钟，秒同步到手机。",
    "ai.chat.me": "把下周 v1.0 发布拆成待办，周二上午十点留两小时专注时间，再加一个仅工作日响的早 9 点闹钟。",
    "ai.chat.ai": "已安排好：在「v1.0 发布」下创建 4 条待办，周二 10:00–12:00 锁定专注日程，并设置仅工作日 09:00 闹钟（自动避开法定节假日），已同步至 iPhone 与 Watch。",
    "ai.step1.t": "自己部署或直接注册",
    "ai.step1.d": "一条命令跑在自己的服务器，或直接在这台主机注册账号。",
    "ai.step2.t": "签发令牌（或 OAuth 登录）",
    "ai.step2.d": "每个 AI 助手单独发一个令牌，不用了随时一键吊销。",
    "ai.step3.t": "粘贴接入任意 MCP 客户端",
    "ai.step3.d": "支持 Antigravity、Claude Code、Codex、Cursor、Grok 与 OpenClaw。",
    "ai.code.agy": "Antigravity CLI (agy)",
    "ai.code.claude": "Claude Code · OAuth 登录（运行后输入 /mcp 选 noted）",
    "ai.code.codex": "Codex · ~/.codex/config.toml",
    "ai.code.generic": "Cursor / Grok / 任意 Streamable HTTP MCP 客户端",
    "ai.hint": "把 <code>&lt;TOKEN&gt;</code> 换成你在「我的账号」里生成的令牌——生成后配置命令会自动填好。",
    "ai.cta": "注册并生成 MCP 令牌",
    "ai.cta.in": "去生成 MCP 令牌",
    "feat.kicker": "面向真实生活打磨",
    "feat.title": "确定性规则优先，<br>AI 改动安全可撤销",
    "c.today.t": "今天时间线",
    "c.today.d": "日程和待办按时间排在一起，进行中的进度和今日目标打卡打开就能看到。",
    "c.safety.t": "Proposal 审批与一键撤销",
    "c.safety.d": "逾期提醒、日程冲突、空档排期、每周回顾全靠纯确定性规则计算（零 Token 消耗）；所有 AI 写入先生成提案待你确认，每一步都可随时撤销。",
    "p.badge": "待确认提案",
    "p.meta": "3 项变更 · 可撤销",
    "p.title": "调整逾期任务并预留专注时段",
    "p.op1": "日程：深度工作 · 周二 10:00–12:00",
    "p.op2": "改期：「交房租」→ 今天 18:00",
    "p.op3": "闹钟：09:00 · 仅工作日（识别法定调休）",
    "p.accept": "批准并写入",
    "p.undo": "随时一键撤销",
    "p.rules.cap": "零大模型确定性规则引擎",
    "p.r1": "日程冲突与逾期检测",
    "p.r2": "目标节奏与 Compass 言行复盘",
    "p.r3": "CortexDB 知识图谱同步",
    "p.free": "0 Token",
    "p.sync": "自动",
    "c.todo.t": "待办可分多次推进",
    "c.todo.d": "记录每次专注时长与完成百分比，而不是只有勾选或未勾选。",
    "c.cal.t": "日历与调休闹钟",
    "c.cal.d": "日/周/月视图、RRULE 重复规则，以及自动识别法定节假日和调休补班的真闹钟。",
    "c.note.t": "Markdown 笔记与 @引用",
    "c.note.d": "Markdown 写作、行内勾选待办、用 @ 关联项目或人物，并可选同步进 CortexDB 图谱。",
    "c.proj.t": "项目",
    "c.proj.d": "把待办、日程、笔记、目标归到同一个终点下，一眼看清进度和剩余天数。",
    "c.goal.t": "目标、大计划与 Compass",
    "c.goal.d": "周期打卡、累计课时、体重等结果指标，以及每周言行一致度复盘。",
    "c.space.t": "工作与个人双空间",
    "c.space.d": "每条记录归属工作或个人，支持分空间筛选，也可按空间关闭 AI 读取权限。",
    "c.watch.t": "Apple Watch 与小组件",
    "c.watch.d": "抬手在手表完成打卡，桌面与锁屏小组件一眼看到下一件事。",
    "c.export.t": "数据完全归你，零锁定",
    "c.export.d": "全部数据存在一个 SQLite 文件里，随时导出 Markdown 笔记、iCalendar 和完整 JSON，或同步到你自己的 CortexDB。",
    "m.standup": "团队站会",
    "m.standup.s": "线上会议 · 30 分钟",
    "m.rent": "交房租",
    "m.overdue": "已逾期",
    "m.monthly": "每月",
    "m.dentist": "牙医复诊",
    "m.dentist.s": "口腔门诊 · 1 小时",
    "m.report": "写周报",
    "m.report.s": "60% · 每周五",
    "m.inprog": "进行中",
    "m.sessions": "已做 3 次 · 共 2 小时 10 分",
    "m.checkins": "今天打卡",
    "m.workout": "健身",
    "m.workout.s": "2/3 本周",
    "m.german": "德语",
    "m.german.s": "0/30 分钟 · 课时 19/40",
    "m.day": "日",
    "m.week": "周",
    "m.month": "月",
    "m.qrev": "季度报告评审",
    "m.qrev.s": "16:00 – 17:30 · 3F 会议室",
    "m.alarm": "节假日闹钟",
    "m.workdays": "仅工作日（含调休）",
    "m.repeat": "重复",
    "m.fridays": "每周五",
    "m.all": "全部",
    "m.personal": "个人",
    "m.work": "工作",
    "m.trip": "旅行计划",
    "m.days": "还剩 41 天",
    "m.today": "今天",
    "m.exp.md": "每篇笔记一个 Markdown 文件",
    "m.exp.ics": "日程与带日期的待办",
    "m.exp.json": "完整可迁移归档",
    "m.exp.kg": "可选知识图谱单向同步",
    "sh.kicker": "30 秒完成自托管",
    "sh.title": "一个程序，一个数据文件",
    "sh.lead": "无需额外数据库，部署在任意 VPS、NAS 或 Mac mini 上，iPhone 客户端和所有 AI 助手直连你的服务器。",
    "sh.docker": "Docker Compose",
    "sh.bin": "单二进制（纯 Go，零 CGO）",
    "sh.f1": "<code>NOTED_MCP_LISTEN</code> 开启远程 Streamable HTTP MCP 与本网页门户",
    "sh.f2": "<code>NOTED_AI_ENABLED=true NOTED_AI_BYOK_ONLY=true</code> 开启纯自带 Key（BYOK）模式，支持 OpenAI / Grok / Gemini / Ollama，服务端零模型成本",
    "sh.f3": "<code>noted mcp</code> 也支持本地 stdio MCP 桥接",
    "sh.gh": "在 GitHub 查看源码与文档",
    "pr.kicker": "简单透明",
    "pr.title": "服务端免费开源，iOS Pro 一次买断",
    "pr.lead": "拒绝月费陷阱，不赚 AI Token 差价。所有 MCP 能力永久免费开放，App 进阶能力与 BYOK 一次买断终身可用。",
    "pr.free.tag": "开源自托管 & 基础版",
    "pr.free.per": "永久免费 · Apache-2.0",
    "pr.free.desc": "完整自托管后端 + iOS 核心客户端，免费直连你正在用的任何 MCP AI 助手。",
    "pr.f1": "开源 Go 单二进制后端 + 单文件 SQLite 存储",
    "pr.f2": "远程 Streamable HTTP & 本地 stdio MCP（Antigravity / Claude Code / Codex / Cursor / Grok）",
    "pr.f3": "无限笔记、日程、待办、项目、目标与节假日闹钟",
    "pr.f4": "确定性智能建议、Proposal 审批与完整撤销历史",
    "pr.f5": "多设备同步 + Markdown / ICS / JSON 随时全量导出",
    "pr.free.cta": "去 GitHub 免费自托管",
    "pr.pro.tag": "Noted Pro · iOS & Watch",
    "pr.pro.per": "一次性买断 · 无月费",
    "pr.pro.desc": "同一 Apple ID 全设备永久生效，连接自托管或官方服务器均可用。",
    "pr.p1": "App 内自带模型 Key（BYOK）无限使用 AI（OpenAI / Grok / Gemini / DeepSeek / Ollama）",
    "pr.p2": "App 内 AI 提问、一句话拆项目、每日简报、笔记摘要与提取待办",
    "pr.p3": "iPhone 桌面与锁屏小组件 + Apple Watch 伴侣端",
    "pr.p4": "自定义主题配色与自由编排今天页模块",
    "pr.p5": "支持独立开源项目持续迭代",
    "pr.pro.cta": "免费注册体验",
    "close.title": "给你的 AI 助手配一个真正靠谱的个人底座",
    "close.desc": "所有数据都在一个 SQLite 文件里，随时导出、随时迁到自己的服务器。",
    "close.signup": "免费注册账号",
    "close.gh": "去 GitHub 点 Star",
    "acct.back": "← 返回产品介绍",
    "acct.title": "我的账号",
    "acct.logout": "退出登录",
    "acct.conn": "接入 AI 助手（MCP）",
    "acct.claude.oauth": "Claude Code · OAuth 登录（终端运行）",
    "acct.claude.hint": "运行后在 Claude Code 输入 <code>/mcp</code>，选择 <b>noted</b> 完成授权。",
    "acct.tok.sub": "也可以为每个客户端单独签发 Bearer 令牌（Antigravity / Codex / Cursor / Grok / OpenClaw），令牌仅在生成时显示一次。",
    "acct.tok.label": "令牌名称",
    "acct.tok.btn": "生成令牌",
    "acct.tok.once": "离开或刷新页面后就看不到了，请现在复制保存。",
    "acct.snip.tok": "Bearer 令牌",
    "acct.snip.agy": "Antigravity CLI (agy)",
    "acct.snip.claude": "Claude Code · Bearer 令牌",
    "acct.snip.codex": "Codex · ~/.codex/config.toml",
    "acct.snip.env": "Codex · 终端环境变量",
    "acct.issued": "已签发的令牌",
    "acct.info": "账号信息",
    "acct.email": "邮箱",
    "acct.mcp": "MCP 地址",
    "acct.pw": "修改密码",
    "acct.pw.cur": "当前密码",
    "acct.pw.new": "新密码",
    "acct.pw.again": "确认新密码",
    "acct.pw.save": "保存新密码",
    "foot.privacy": "隐私政策",
    "foot.terms": "用户协议",
    "foot.support": "支持",
    "foot.mcp": "MCP 地址",
  };

  const ORIG_TEXT = new WeakMap();
  const ORIG_HTML = new WeakMap();
  let lang = detectLang();

  function detectLang() {
    try {
      const q = new URLSearchParams(location.search).get("lang");
      if (q === "zh" || q === "en") {
        localStorage.setItem("noted_lang", q);
        return q;
      }
      const saved = localStorage.getItem("noted_lang");
      if (saved === "zh" || saved === "en") return saved;
    } catch (e) { /* storage unavailable */ }
    return (navigator.language || "").toLowerCase().startsWith("zh") ? "zh" : "en";
  }

  function tr(en, zhText) { return lang === "zh" ? zhText : en; }

  function applyLang() {
    document.documentElement.lang = lang === "zh" ? "zh-CN" : "en";
    document.title = lang === "zh"
      ? "Noted — 专为 AI Agent 打造的开源自托管笔记与日程底座"
      : "Noted — Self-Hosted Notes, Calendar & Tasks Backend for AI Agents";

    document.querySelectorAll("[data-i18n]").forEach((el) => {
      if (!ORIG_TEXT.has(el)) ORIG_TEXT.set(el, el.textContent);
      const key = el.getAttribute("data-i18n");
      if (lang === "zh" && ZH[key] !== undefined) el.textContent = ZH[key];
      else el.textContent = ORIG_TEXT.get(el);
    });
    document.querySelectorAll("[data-i18n-html]").forEach((el) => {
      if (!ORIG_HTML.has(el)) ORIG_HTML.set(el, el.innerHTML);
      const key = el.getAttribute("data-i18n-html");
      if (lang === "zh" && ZH[key] !== undefined) el.innerHTML = ZH[key];
      else el.innerHTML = ORIG_HTML.get(el);
    });

    const toggle = $("lang-toggle");
    if (toggle) toggle.textContent = lang === "zh" ? "EN" : "中文";

    const nl = $("new-label");
    if (nl) nl.placeholder = tr("Label, e.g. Antigravity", "名称，如 Antigravity / Grok");
    const pn = $("pw-new");
    if (pn) pn.placeholder = tr("At least 8 characters", "至少 8 位");
    const ap = $("auth-password");
    if (ap) ap.placeholder = tr("At least 8 characters", "至少 8 位");

    updateSignedInCopy();
    setMode(mode);
  }

  function toggleLang() {
    lang = lang === "zh" ? "en" : "zh";
    try { localStorage.setItem("noted_lang", lang); } catch (e) { /* ignore */ }
    applyLang();
    if (me && !$("account-view").hidden) loadTokens();
  }

  // ---- API ----

  async function api(method, path, body) {
    const opts = { method, headers: {}, credentials: "same-origin" };
    if (method !== "GET") opts.headers["X-Noted"] = "1";
    if (body !== undefined) {
      opts.headers["Content-Type"] = "application/json";
      opts.body = JSON.stringify(body);
    }
    let res;
    try {
      res = await fetch(path, opts);
    } catch (e) {
      throw { status: 0, message: tr("Network error, please try again", "网络出错，请稍后再试") };
    }
    let data = {};
    try { data = await res.json(); } catch (e) { /* empty body */ }
    if (!res.ok) throw { status: res.status, message: data.error || "" };
    return data;
  }

  function errText(err, ctx) {
    const m = (err && err.message) || "";
    const s = err && err.status;
    if (s === 0) return m;
    if (s === 429) return tr("Too many attempts, please retry in 10 minutes", "失败次数过多，请 10 分钟后再试");
    if (/wrong email or password/.test(m)) return tr("Incorrect email or password", "邮箱或密码不正确");
    if (/sign-up is closed/.test(m)) return tr("Sign-up is closed on this server", "这台服务器暂未开放注册");
    if (s === 409) {
      return ctx === "password"
        ? tr("This email is already used by another account", "该邮箱已被其他账号使用")
        : tr("This email is already registered — please sign in", "该邮箱已注册，请直接登录");
    }
    if (/password must be/.test(m)) return tr("Password must be 8 to 128 characters", "密码需为 8 到 128 个字符");
    if (/email/.test(m) && s === 400) return tr("Please enter a valid email address", "请输入有效的邮箱地址");
    if (/current password is wrong/.test(m)) return tr("Current password is incorrect", "当前密码不正确");
    if (/current password is required/.test(m)) return tr("Please enter your current password", "请输入当前密码");
    if (/label is longer/.test(m)) return tr("Label can be at most 60 characters", "名称最多 60 个字符");
    if (s === 401) return tr("Session expired, please sign in again", "登录已失效，请重新登录");
    return tr("Something went wrong" + (m ? ": " + m : ""), "出错了" + (m ? "：" + m : "，请稍后再试"));
  }

  // ---- small UI helpers ----

  let toastTimer;
  function toast(text) {
    const t = $("toast");
    t.textContent = text;
    t.classList.add("show");
    clearTimeout(toastTimer);
    toastTimer = setTimeout(() => t.classList.remove("show"), 1800);
  }

  function legacyCopy(text) {
    const ta = document.createElement("textarea");
    ta.value = text;
    ta.setAttribute("readonly", "");
    ta.style.position = "fixed";
    ta.style.top = "0";
    ta.style.left = "0";
    ta.style.opacity = "0";
    ta.style.fontSize = "16px";
    document.body.appendChild(ta);
    ta.focus();
    ta.select();
    ta.setSelectionRange(0, text.length);
    let ok = false;
    try { ok = document.execCommand("copy"); } catch (e) { ok = false; }
    document.body.removeChild(ta);
    return ok;
  }

  function selectNode(node) {
    const r = document.createRange();
    r.selectNodeContents(node);
    const sel = window.getSelection();
    sel.removeAllRanges();
    sel.addRange(r);
  }

  async function copyFrom(node, btn) {
    const text = node.textContent;
    let ok = false;
    if (navigator.clipboard && window.isSecureContext) {
      try { await navigator.clipboard.writeText(text); ok = true; } catch (e) { ok = false; }
    }
    if (!ok) ok = legacyCopy(text);
    if (!ok) {
      selectNode(node);
      toast(tr("Selected — press Cmd/Ctrl+C", "已选中，请手动复制"));
      return;
    }
    toast(tr("Copied", "已复制"));
    if (btn) {
      const label = tr("Copy", "复制");
      btn.textContent = tr("Copied", "已复制");
      btn.classList.add("done");
      clearTimeout(btn._t);
      btn._t = setTimeout(() => { btn.textContent = tr("Copy", "复制"); btn.classList.remove("done"); }, 1600);
    }
  }

  function fmt(ts) {
    if (!ts) return "";
    const d = new Date(ts);
    if (isNaN(d)) return "";
    const p2 = (n) => String(n).padStart(2, "0");
    if (lang === "zh") {
      const year = d.getFullYear() !== new Date().getFullYear() ? d.getFullYear() + "年" : "";
      return year + (d.getMonth() + 1) + "月" + d.getDate() + "日 " + p2(d.getHours()) + ":" + p2(d.getMinutes());
    }
    const yr = d.getFullYear() !== new Date().getFullYear() ? d.getFullYear() + "-" : "";
    return yr + p2(d.getMonth() + 1) + "-" + p2(d.getDate()) + " " + p2(d.getHours()) + ":" + p2(d.getMinutes());
  }

  function openDialog(d) {
    if (typeof d.showModal === "function") {
      if (!d.open) d.showModal();
    } else {
      d.setAttribute("open", "");
    }
  }
  function closeDialog(d) {
    if (typeof d.close === "function") d.close();
    else d.removeAttribute("open");
  }

  function confirmBox(title, msg, yes) {
    const d = $("confirm-dlg");
    $("confirm-title").textContent = title;
    $("confirm-msg").textContent = msg;
    $("confirm-yes").textContent = yes;
    return new Promise((resolve) => {
      const done = (v) => {
        $("confirm-yes").onclick = null;
        $("confirm-no").onclick = null;
        d.onclose = null;
        closeDialog(d);
        resolve(v);
      };
      $("confirm-yes").onclick = () => done(true);
      $("confirm-no").onclick = () => done(false);
      d.onclose = () => done(false);
      openDialog(d);
      $("confirm-no").focus();
    });
  }

  // ---- views ----

  function updateSignedInCopy() {
    const go = $("ai-go");
    if (!go) return;
    go.textContent = me
      ? tr("Mint MCP token", "去生成 MCP 令牌")
      : tr("Sign up & mint MCP token", "注册并生成 MCP 令牌");
  }

  function setSignedIn(account) {
    me = account;
    $("bar-out").hidden = !!me;
    $("bar-in").hidden = !me;
    if (me) {
      const name = me.email || me.user_name || "";
      $("bar-avatar").textContent = name.charAt(0).toUpperCase();
    }
    updateSignedInCopy();
  }

  function showView(which) {
    $("intro-view").hidden = which !== "intro";
    $("account-view").hidden = which !== "account";
    document.querySelectorAll(".nav a").forEach((a) => { a.hidden = which === "account"; });
  }

  function route() {
    const h = location.hash;
    if (h === "#account") {
      if (!me) {
        showView("intro");
        openAuth("login");
        return;
      }
      showView("account");
      window.scrollTo(0, 0);
      $("acct-h").focus({ preventScroll: true });
      loadTokens();
      return;
    }
    showView("intro");
    if (h === "#intro") {
      window.scrollTo(0, 0);
    } else if (h.length > 1) {
      const el = document.getElementById(h.slice(1));
      if (el) el.scrollIntoView();
    }
  }

  function goAccount() {
    if (location.hash === "#account") route();
    else location.hash = "#account";
  }

  // ---- sign in / sign up ----

  function setMode(m) {
    mode = m;
    const login = m === "login";
    $("tab-login").setAttribute("aria-selected", String(login));
    $("tab-signup").setAttribute("aria-selected", String(!login));
    $("auth-title").textContent = login ? tr("Sign in to Noted", "登录 Noted") : tr("Create Noted Account", "注册 Noted");
    $("auth-sub").textContent = login
      ? tr("Sign in with your email and password.", "用注册时的邮箱和密码登录。")
      : tr("Create an account to mint MCP tokens for your AI agents.", "用邮箱注册，马上就能给 AI 助手生成 MCP 令牌。");
    $("auth-submit").textContent = login ? tr("Sign in", "登录") : tr("Sign up", "注册");
    $("auth-password").setAttribute("autocomplete", login ? "current-password" : "new-password");
    $("auth-switch-t").textContent = login ? tr("No account yet?", "还没有账号？") : tr("Already have an account?", "已经有账号？");
    $("auth-switch").textContent = login ? tr("Sign up", "注册") : tr("Sign in", "登录");
    $("auth-err").textContent = "";
  }

  function openAuth(m) {
    if (me) { goAccount(); return; }
    setMode(m);
    openDialog($("auth-dlg"));
    $("auth-email").focus();
  }

  async function submitAuth(ev) {
    ev.preventDefault();
    const email = $("auth-email").value.trim();
    const password = $("auth-password").value;
    $("auth-err").textContent = "";
    if (!email || email.indexOf("@") < 1) { $("auth-err").textContent = tr("Please enter a valid email address", "请输入有效的邮箱地址"); $("auth-email").focus(); return; }
    if (password.length < 8) { $("auth-err").textContent = tr("Password must be at least 8 characters", "密码至少 8 位"); $("auth-password").focus(); return; }
    const btn = $("auth-submit");
    btn.disabled = true;
    try {
      await api("POST", mode === "login" ? "/api/login" : "/api/signup", { email, password });
      $("auth-password").value = "";
      await loadMe();
      closeDialog($("auth-dlg"));
      toast(mode === "login" ? tr("Signed in", "已登录") : tr("Account created", "注册成功"));
      goAccount();
    } catch (e) {
      $("auth-err").textContent = errText(e, mode);
    } finally {
      btn.disabled = false;
    }
  }

  // ---- account ----

  async function loadMe() {
    const a = await api("GET", "/api/me");
    if (a.mcp_url) mcpURL = a.mcp_url;
    const email = a.email || a.user_name;
    $("acct-email").textContent = email;
    $("info-email").textContent = email;
    $("pw-user").value = a.email || "";
    $("mcp-url").textContent = mcpURL;
    $("snip-claude-oauth").textContent = "claude mcp add --scope user --transport http noted " + mcpURL;
    setSignedIn(a);
  }

  function emptyRow(text) {
    const p = document.createElement("div");
    p.className = "empty";
    p.textContent = text;
    return p;
  }

  async function loadTokens() {
    const list = $("tokens");
    let data;
    try {
      data = await api("GET", "/api/tokens");
    } catch (e) {
      if (e.status === 401) return signedOut();
      list.replaceChildren(emptyRow(errText(e)));
      return;
    }
    const tokens = data.tokens || [];
    $("tok-count").textContent = tokens.length ? (lang === "zh" ? tokens.length + " 个" : String(tokens.length)) : "";
    if (tokens.length === 0) {
      list.replaceChildren(emptyRow(tr("No active tokens yet", "还没有令牌")));
      return;
    }
    const rows = tokens.map((t) => {
      const row = document.createElement("div");
      row.className = "item";
      const main = document.createElement("div");
      main.className = "main";
      const name = document.createElement("div");
      name.className = "name";
      name.textContent = t.label || tr("(untitled)", "(未命名)");
      if (t.current) {
        const b = document.createElement("span");
        b.className = "badge";
        b.textContent = tr("This session", "当前网页");
        name.appendChild(b);
      }
      const meta = document.createElement("div");
      meta.className = "meta";
      meta.textContent = lang === "zh"
        ? fmt(t.create_time) + " 创建 · " + (t.last_used_time ? "最近使用 " + fmt(t.last_used_time) : "从未使用")
        : "Created " + fmt(t.create_time) + " · " + (t.last_used_time ? "Last used " + fmt(t.last_used_time) : "Never used");
      main.append(name, meta);
      const btn = document.createElement("button");
      btn.type = "button";
      btn.className = "revoke";
      btn.textContent = tr("Revoke", "吊销");
      btn.setAttribute("aria-label", tr("Revoke ", "吊销 ") + (t.label || tr("untitled", "未命名")));
      btn.addEventListener("click", () => revoke(t));
      row.append(main, btn);
      return row;
    });
    list.replaceChildren(...rows);
  }

  async function revoke(t) {
    const label = t.label || tr("untitled", "未命名");
    const ok = t.current
      ? await confirmBox(
          tr("Revoke current browser session?", "吊销当前网页的令牌？"),
          tr("This is your active browser login token and will sign you out.", "这是这个网页的登录令牌，吊销后会退出登录。"),
          tr("Revoke & sign out", "吊销并退出"))
      : await confirmBox(
          tr('Revoke "' + label + '"?', "吊销「" + label + "」？"),
          tr("Any agent using this token will lose access immediately.", "用这个令牌的助手会立即断开。"),
          tr("Revoke", "吊销"));
    if (!ok) return;
    try {
      await api("DELETE", "/api/tokens/" + encodeURIComponent(t.id));
      if (t.current) return signedOut();
      if (t.id === shownTokenID) hideResult();
      toast(tr("Revoked", "已吊销"));
      await loadTokens();
    } catch (e) {
      if (e.status === 401) return signedOut();
      toast(errText(e));
    }
  }

  async function createToken(ev) {
    ev.preventDefault();
    $("new-err").textContent = "";
    const label = $("new-label").value.trim();
    const btn = $("new-submit");
    btn.disabled = true;
    try {
      const res = await api("POST", "/api/tokens", { label });
      const tok = res.token;
      const name = (res.info && res.info.label) || label || tr("untitled", "未命名");
      $("new-callout-title").textContent = lang === "zh" ? "新令牌「" + name + "」" : 'New token "' + name + '"';
      $("tok").textContent = tok;
      $("snip-agy").textContent =
        'agy mcp add --header "Authorization: Bearer ' + tok + '" noted ' + mcpURL;
      $("snip-claude").textContent =
        "claude mcp add --scope user --transport http noted " + mcpURL + ' --header "Authorization: Bearer ' + tok + '"';
      $("snip-codex").textContent =
        '[mcp_servers.noted]\nurl = "' + mcpURL + '"\nbearer_token_env_var = "NOTED_TOKEN"';
      $("snip-env").textContent = "export NOTED_TOKEN=" + tok;
      $("new-result").hidden = false;
      shownTokenID = (res.info && res.info.id) || "";
      $("new-label").value = "";
      await loadTokens();
      $("new-result").scrollIntoView({ behavior: matchMedia("(prefers-reduced-motion: reduce)").matches ? "auto" : "smooth", block: "start" });
    } catch (e) {
      if (e.status === 401) return signedOut();
      $("new-err").textContent = errText(e);
    } finally {
      btn.disabled = false;
    }
  }

  async function changePassword(ev) {
    ev.preventDefault();
    $("pw-err").textContent = "";
    $("pw-ok").textContent = "";
    const cur = $("pw-current").value;
    const pw = $("pw-new").value;
    if (!cur) { $("pw-err").textContent = tr("Please enter your current password", "请输入当前密码"); return; }
    if (pw.length < 8) { $("pw-err").textContent = tr("New password must be at least 8 characters", "新密码至少 8 位"); return; }
    if (pw !== $("pw-again").value) { $("pw-err").textContent = tr("New passwords do not match", "两次输入的新密码不一致"); return; }
    const btn = $("pw-submit");
    btn.disabled = true;
    btn.textContent = tr("Saving…", "正在保存…");
    try {
      await api("POST", "/api/password", { current_password: cur, password: pw });
      const u = $("pw-user").value;
      $("pw-form").reset();
      $("pw-user").value = u;
      $("pw-ok").textContent = tr("Password updated", "密码已更新");
    } catch (e) {
      if (e.status === 401) return signedOut();
      $("pw-err").textContent = errText(e, "password");
    } finally {
      btn.disabled = false;
      btn.textContent = tr("Save new password", "保存新密码");
    }
  }

  async function logout() {
    try { await api("POST", "/api/logout"); } catch (e) { /* signed out anyway */ }
    signedOut();
    toast(tr("Signed out", "已退出登录"));
  }

  function hideResult() {
    ["tok", "snip-agy", "snip-claude", "snip-codex", "snip-env", "new-callout-title"].forEach((id) => {
      const el = $(id);
      if (el) el.textContent = "";
    });
    $("new-result").hidden = true;
    shownTokenID = "";
  }

  function signedOut() {
    hideResult();
    $("tokens").replaceChildren();
    setSignedIn(null);
    if (location.hash) history.replaceState(null, "", location.pathname);
    showView("intro");
    window.scrollTo(0, 0);
  }

  // ---- wiring ----

  document.addEventListener("DOMContentLoaded", async () => {
    applyLang();
    $("lang-toggle").addEventListener("click", toggleLang);
    document.querySelectorAll("[data-auth]").forEach((b) => {
      b.addEventListener("click", () => openAuth(b.getAttribute("data-auth")));
    });
    document.querySelectorAll("[data-copy]").forEach((b) => {
      b.addEventListener("click", () => copyFrom($(b.getAttribute("data-copy")), b));
    });
    document.querySelectorAll("[data-label]").forEach((b) => {
      if (!b.classList.contains("chip")) return;
      b.addEventListener("click", () => { $("new-label").value = b.getAttribute("data-label"); $("new-label").focus(); });
    });
    $("tab-login").addEventListener("click", () => setMode("login"));
    $("tab-signup").addEventListener("click", () => setMode("signup"));
    $("auth-switch").addEventListener("click", () => setMode(mode === "login" ? "signup" : "login"));
    $("auth-form").addEventListener("submit", submitAuth);
    $("auth-dlg").addEventListener("click", (ev) => { if (ev.target === ev.currentTarget) closeDialog(ev.currentTarget); });
    $("new-form").addEventListener("submit", createToken);
    $("pw-form").addEventListener("submit", changePassword);
    $("logout").addEventListener("click", logout);
    window.addEventListener("hashchange", route);

    try {
      await loadMe();
    } catch (e) {
      setSignedIn(null);
    }
    if (me && !location.hash) history.replaceState(null, "", "#account");
    route();
  });
})();
