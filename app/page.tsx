"use client";

import { useEffect, useMemo, useState, type CSSProperties } from "react";
import { catalogStones, type Stone, type StoneId } from "@/lib/catalog";

type Language = "EN" | "ZH";
type Currency = "USD" | "EUR" | "GBP";

type BagItem = {
  id: string;
  stoneIds: StoneId[];
  diameter: number;
  wrist: number;
  priceUsd: number;
};

const displayRates: Record<Currency, number> = { USD: 1, EUR: 0.875, GBP: 0.745 };

function formatPrice(valueInUsd: number, currency: Currency, language: Language) {
  return new Intl.NumberFormat(language === "ZH" ? "zh-CN" : "en-US", {
    style: "currency",
    currency,
    maximumFractionDigits: 0,
  }).format(valueInUsd * displayRates[currency]);
}

const navItems = [
  {
    id: "design",
    label: "Design",
    labelZh: "定制",
    eyebrow: "AURA Studio",
    title: "Make your wrist a language.",
    titleZh: "把手腕，变成一种语言。",
    links: [
      ["3D Bracelet Studio", "3D 手串设计器", "Build bead by bead", "逐颗选择与编排"],
      ["Signature Sets", "灵感预设", "Begin from a finished feeling", "从一种状态开始"],
      ["Saved Designs", "我的设计", "Return to every version", "回到每一个版本"],
    ],
  },
  {
    id: "stones",
    label: "Stones",
    labelZh: "晶石",
    eyebrow: "Mineral library",
    title: "Choose material with a point of view.",
    titleZh: "每一颗，都有自己的质地。",
    links: [
      ["Stone Index", "晶石图鉴", "Colour, material and origin", "色泽、材质与来源"],
      ["New Arrivals", "新到晶石", "Small-batch natural finds", "小批量天然甄选"],
      ["Care Notes", "养护说明", "Keep the finish luminous", "让光泽留得更久"],
    ],
  },
  {
    id: "discover",
    label: "Discover",
    labelZh: "探索",
    eyebrow: "Personal edit",
    title: "Start with how you want to feel.",
    titleZh: "先从你想拥有的状态开始。",
    links: [
      ["Mood Edit", "情绪灵感", "A calmer way to choose", "更从容地选择"],
      ["Style Match", "穿搭匹配", "Let colour lead", "让色彩带路"],
      ["Personal Codes", "你的个人代码", "Birthday, zodiac and MBTI", "生日、星座与 MBTI"],
    ],
  },
  {
    id: "circle",
    label: "Circle",
    labelZh: "社区",
    eyebrow: "The AURA circle",
    title: "A public record of personal taste.",
    titleZh: "让独特，被温柔地看见。",
    links: [
      ["Designed by You", "来自你们的设计", "See the latest public pieces", "浏览最新公开作品"],
      ["Pride Edit", "自我表达", "Colour without labels", "不被标签定义的色彩"],
      ["Recreate a Look", "复刻灵感", "Make a design your own", "把喜欢变成自己的版本"],
    ],
  },
];

const communityDesigns = [
  { name: "Tide after rain", by: "Mika", stones: ["aqua", "clear", "citrine"], likes: "1.8k" },
  { name: "Soft but certain", by: "Jo", stones: ["rose", "smoky", "clear"], likes: "846" },
  { name: "No fixed colour", by: "Ari", stones: ["amethyst", "aqua", "rose"], likes: "2.4k" },
];

const moodOptions = [
  ["Clear-headed", "清醒一点"],
  ["More grounded", "更笃定些"],
  ["Open to colour", "更自在地表达"],
  ["A softer day", "让今天柔和些"],
];

function copy(language: Language, english: string, chinese: string) {
  return language === "EN" ? english : chinese;
}

export default function Home() {
  const [language, setLanguage] = useState<Language>("EN");
  const [languageReady, setLanguageReady] = useState(false);
  const [currency, setCurrency] = useState<Currency>("USD");
  const [activeMenu, setActiveMenu] = useState<string | null>(null);
  const [mobileMenuOpen, setMobileMenuOpen] = useState(false);
  const [stones, setStones] = useState<Stone[]>(catalogStones);
  const [selected, setSelected] = useState<StoneId[]>(["aqua", "clear", "citrine"]);
  const [diameter, setDiameter] = useState(8);
  const [wrist, setWrist] = useState(16);
  const [mood, setMood] = useState(0);
  const [bag, setBag] = useState<BagItem[]>([]);
  const [bagReady, setBagReady] = useState(false);
  const [bagOpen, setBagOpen] = useState(false);
  const [toast, setToast] = useState("");
  const [tilt, setTilt] = useState({ x: 0, y: 0 });

  const selectedStones = useMemo(
    () => selected.map((id) => stones.find((stone) => stone.id === id)).filter((stone): stone is Stone => Boolean(stone)),
    [selected],
  );

  const price = useMemo(
    () => 84 + selectedStones.reduce((total, stone) => total + stone.price, 0) * 2 + (diameter - 6) * 9,
    [diameter, selectedStones],
  );

  useEffect(() => {
    if (!toast) return;
    const timeout = window.setTimeout(() => setToast(""), 2600);
    return () => window.clearTimeout(timeout);
  }, [toast]);

  useEffect(() => {
    try {
      const savedLanguage = window.localStorage.getItem("aura-language");
      if (savedLanguage === "EN" || savedLanguage === "ZH") setLanguage(savedLanguage);
    } catch {
      // Language switching still works when storage is unavailable.
    }
    setLanguageReady(true);
  }, []);

  useEffect(() => {
    if (!languageReady) return;
    document.documentElement.lang = language === "ZH" ? "zh-CN" : "en";
    document.title = copy(language, "AURA | Personalized Crystal Studio", "AURA｜个性化水晶定制工作室");
    const description = copy(language, "A global crystal design studio for personal expression, style and material-led rituals.", "从个人表达、穿搭与材质出发的水晶定制工作室。");
    document.querySelector('meta[name="description"]')?.setAttribute("content", description);
    try {
      window.localStorage.setItem("aura-language", language);
    } catch {
      // Keep the current session usable when storage is unavailable.
    }
  }, [language, languageReady]);

  useEffect(() => {
    let mounted = true;

    fetch("/api/stones", { cache: "no-store" })
      .then((response) => (response.ok ? response.json() : null))
      .then((payload: { items?: Stone[] } | null) => {
        if (mounted && payload?.items?.length) setStones(payload.items);
      })
      .catch(() => undefined);

    return () => {
      mounted = false;
    };
  }, []);

  useEffect(() => {
    try {
      const savedBag = window.localStorage.getItem("aura-bag");
      if (savedBag) {
        const parsedBag: unknown = JSON.parse(savedBag);
        if (Array.isArray(parsedBag)) setBag(parsedBag as BagItem[]);
      }
    } catch {
      window.localStorage.removeItem("aura-bag");
    }
    setBagReady(true);
  }, []);

  useEffect(() => {
    if (!bagReady) return;
    window.localStorage.setItem("aura-bag", JSON.stringify(bag));
  }, [bag, bagReady]);

  useEffect(() => {
    if (!bagOpen) return;
    const closeOnEscape = (event: KeyboardEvent) => {
      if (event.key === "Escape") setBagOpen(false);
    };
    document.addEventListener("keydown", closeOnEscape);
    return () => document.removeEventListener("keydown", closeOnEscape);
  }, [bagOpen]);

  const toggleStone = (id: StoneId) => {
    setSelected((current) => {
      if (current.includes(id)) {
        return current.length > 1 ? current.filter((stone) => stone !== id) : current;
      }
      return [...current.slice(-2), id];
    });
  };

  const useCommunityDesign = (ids: string[]) => {
    setSelected(ids as StoneId[]);
    document.querySelector("#studio")?.scrollIntoView({ behavior: "smooth", block: "start" });
    setToast(copy(language, "Design loaded into your studio.", "灵感已载入设计器。"));
  };

  const addToBag = () => {
    setBag((items) => [
      ...items,
      {
        id: `${Date.now()}-${Math.random().toString(36).slice(2, 8)}`,
        stoneIds: [...selected],
        diameter,
        wrist,
        priceUsd: price,
      },
    ]);
    setBagOpen(true);
    setToast(copy(language, "Your design is in the bag.", "你的设计已加入购物袋。"));
  };

  const bagSubtotal = bag.reduce((total, item) => total + item.priceUsd, 0);

  const beadCount = Math.round(18 + (wrist - 15) * 1.35);
  const braceletBeads = Array.from({ length: beadCount }, (_, index) => selectedStones[index % selectedStones.length]);

  return (
    <main>
      <header className="site-header">
        <a className="brand" href="#top" aria-label={copy(language, "AURA home", "AURA 首页")}>
          <span className="brand-mark" aria-hidden="true">A</span>
          <span>AURA</span>
        </a>

        <nav className={`main-nav ${mobileMenuOpen ? "mobile-open" : ""}`} aria-label={copy(language, "Primary navigation", "主导航")}>
          {navItems.map((item) => (
            <div
              className="nav-item"
              key={item.id}
              onMouseEnter={() => setActiveMenu(item.id)}
              onMouseLeave={() => setActiveMenu(null)}
            >
              <button
                type="button"
                aria-expanded={activeMenu === item.id}
                onFocus={() => setActiveMenu(item.id)}
                onClick={() => setActiveMenu(activeMenu === item.id ? null : item.id)}
              >
                {copy(language, item.label, item.labelZh)}
              </button>
              <section className={`mega-menu ${activeMenu === item.id ? "is-open" : ""}`} aria-label={copy(language, item.label, item.labelZh)}>
                <div className="mega-intro">
                  <p>{item.eyebrow}</p>
                  <h2>{copy(language, item.title, item.titleZh)}</h2>
                </div>
                <div className="mega-links">
                  {item.links.map(([title, titleZh, note, noteZh]) => (
                    <a href={item.id === "design" ? "#studio" : item.id === "circle" ? "#circle" : "#discover"} key={title} onClick={() => setActiveMenu(null)}>
                      <strong>{copy(language, title, titleZh)}</strong>
                      <span>{copy(language, note, noteZh)}</span>
                    </a>
                  ))}
                </div>
              </section>
            </div>
          ))}
        </nav>

        <div className="header-actions">
          <label className="currency-control">
            <span className="sr-only">{copy(language, "Currency", "货币")}</span>
            <select className="currency-select" value={currency} onChange={(event) => setCurrency(event.target.value as Currency)} aria-label={copy(language, "Currency", "货币")}>
              <option value="USD">USD</option>
              <option value="EUR">EUR</option>
              <option value="GBP">GBP</option>
            </select>
          </label>
          <button className="language-toggle" type="button" aria-label={copy(language, "Switch to Chinese", "切换到英文")} onClick={() => setLanguage(language === "EN" ? "ZH" : "EN")}>
            {language === "EN" ? "中文" : "EN"}
          </button>
          <button className="bag-button" type="button" aria-haspopup="dialog" onClick={() => setBagOpen(true)}>
            {copy(language, "Bag", "购物袋")} <span>{bag.length}</span>
          </button>
          <button className="mobile-menu-button" type="button" aria-expanded={mobileMenuOpen} aria-label={copy(language, mobileMenuOpen ? "Close menu" : "Open menu", mobileMenuOpen ? "关闭菜单" : "打开菜单")} onClick={() => setMobileMenuOpen(!mobileMenuOpen)}>
            {mobileMenuOpen ? copy(language, "Close", "关闭") : copy(language, "Menu", "菜单")}
          </button>
        </div>
      </header>

      <div className="shipping-strip" role="status">
        <span>{copy(language, "Global delivery", "全球配送")}</span>
        <span>USD · EUR · GBP</span>
        <span>{copy(language, "Delivery and taxes calculated at checkout", "运费与税费将在结账时计算")}</span>
      </div>

      <section className="hero" id="top">
        <img src="/lumi-hero.png" alt={copy(language, "AURA custom crystal bracelet in sea-green, clear and amber stones", "由海绿色、透明与琥珀色水晶组成的 AURA 定制手串")} />
        <div className="hero-shade" aria-hidden="true" />
        <div className="hero-copy">
          <p className="overline">{copy(language, "AURA / GLOBAL CRYSTAL STUDIO", "AURA / 全球水晶定制工作室")}</p>
          <h1>{copy(language, "Personalized crystal bracelets.", "为你的状态，定制一条水晶手串。")}</h1>
          <p className="hero-description">
            {copy(language, "Material-led design for how you dress, feel and move through the day.", "从穿搭、情绪与当下状态出发，做一条真正属于你的手串。")}
          </p>
          <div className="hero-actions">
            <a className="button button-light" href="#studio">{copy(language, "Start your design", "开始定制")}</a>
            <a className="text-action light" href="#discover">{copy(language, "Find your edit", "探索你的灵感")}</a>
          </div>
        </div>
        <a className="scroll-cue" href="#discover" aria-label={copy(language, "Scroll to discover", "向下探索")}>
          <span>{copy(language, "Designed for the way you are.", "按你本来的样子来设计。")}</span>
          <i aria-hidden="true" />
        </a>
      </section>

      <section className="intro-section" id="discover">
        <div className="intro-heading reveal-block">
          <p className="overline">{copy(language, "BEYOND A MOOD BOARD", "不止于灵感拼贴")}</p>
          <h2>{copy(language, "An edit for the whole self.", "从完整的你，开始选择。")}</h2>
        </div>
        <div className="intro-copy reveal-block">
          <p>{copy(language, "AURA begins with material and personal taste. Use colour, outfit and mood as your first language; add birthday, zodiac or MBTI only when it feels useful.", "AURA 从材质与个人审美开始。你可以先按色彩、穿搭、心情选择；生日、星座与 MBTI 只在你想参考时出现。")}</p>
          <a className="text-action" href="#profile">{copy(language, "Explore your personal edit", "探索个性化灵感")}</a>
        </div>
      </section>

      <section className="editorial-grid" aria-label={copy(language, "AURA capabilities", "AURA 特色服务")}>
        <article className="editorial-panel mineral-panel">
          <p className="overline">{copy(language, "MATERIAL FIRST", "材质为先")}</p>
          <h2>{copy(language, "No identical stones. No identical people.", "没有两颗相同的晶石，也没有两个相同的你。")}</h2>
          <div className="mineral-strata" aria-hidden="true"><span /><span /><span /><span /></div>
        </article>
        <article className="editorial-panel coral-panel">
          <p className="overline">{copy(language, "SELF-EXPRESSION", "自我表达")}</p>
          <h2>{copy(language, "Colour is for everyone.", "色彩，本就不该被定义。")}</h2>
          <p>{copy(language, "Pride Edit celebrates self-expression through colour, without assigning an identity to anyone.", "自我表达系列以色彩庆祝不同的存在，而不替任何人定义身份。")}</p>
          <a className="text-action" href="#circle">{copy(language, "Enter Pride Edit", "进入自我表达系列")}</a>
        </article>
      </section>

      <section className="studio-section" id="studio">
        <div className="studio-heading reveal-block">
          <p className="overline">{copy(language, "AURA STUDIO / LIVE", "AURA 工作室 / 实时预览")}</p>
          <h2>{copy(language, "Build it bead by bead.", "从一颗珠子，开始设计。")}</h2>
          <p>{copy(language, "Your design changes with every choice. The preview keeps pace.", "每一个选择都会即时改变设计，预览始终跟上你的想法。")}</p>
        </div>

        <div className="studio-shell">
          <section className="bracelet-stage" aria-label={copy(language, "Live bracelet preview", "手串实时预览")}>
            <div
              className="bracelet-tilt"
              style={{ "--tilt-x": `${tilt.x}deg`, "--tilt-y": `${tilt.y}deg` } as CSSProperties}
              onPointerMove={(event) => {
                const bounds = event.currentTarget.getBoundingClientRect();
                setTilt({ x: ((event.clientY - bounds.top) / bounds.height - 0.5) * -8, y: ((event.clientX - bounds.left) / bounds.width - 0.5) * 8 });
              }}
              onPointerLeave={() => setTilt({ x: 0, y: 0 })}
            >
              <div className="bracelet-ring" aria-hidden="true">
                <span className="bracelet-cord" />
                {braceletBeads.map((stone, index) => (
                  <span
                    className={`bracelet-bead tone-${stone.tone}`}
                    key={`${stone.id}-${index}`}
                    style={{ "--bead-angle": `${(360 / braceletBeads.length) * index}deg` } as CSSProperties}
                  />
                ))}
              </div>
            </div>
            <div className="stage-readout">
              <div><span>{copy(language, "Beads", "珠数")}</span><strong>{beadCount}</strong></div>
              <div><span>{copy(language, "Wrist", "手围")}</span><strong>{wrist} cm</strong></div>
              <div><span>{copy(language, "From", "起价")}</span><strong>{formatPrice(price, currency, language)}</strong></div>
            </div>
          </section>

          <section className="studio-controls" aria-label={copy(language, "Bracelet controls", "手串定制选项")}>
            <div className="control-section">
              <div className="control-label"><span>{copy(language, "Select up to three stones", "选择至多三种晶石")}</span><small>{selectedStones.map((stone) => copy(language, stone.name, stone.nameZh)).join(" / ")}</small></div>
              <div className="stone-picker">
                {stones.map((stone) => (
                  <button className={`stone-choice ${selected.includes(stone.id) ? "selected" : ""}`} type="button" key={stone.id} onClick={() => toggleStone(stone.id)} aria-pressed={selected.includes(stone.id)}>
                    <span className={`stone-orb tone-${stone.tone}`} aria-hidden="true" />
                    <span><strong>{copy(language, stone.name, stone.nameZh)}</strong><small>{copy(language, stone.note, stone.noteZh)}</small></span>
                  </button>
                ))}
              </div>
            </div>

            <div className="control-section split-controls">
              <label>
                <span>{copy(language, "Wrist size", "手围")}</span>
                <input type="range" min="13" max="21" step="0.5" value={wrist} aria-label={copy(language, "Wrist size in centimetres", "手围，单位厘米")} aria-valuetext={`${wrist} ${copy(language, "centimetres", "厘米")}`} onChange={(event) => setWrist(Number(event.target.value))} />
              </label>
              <div>
                <span>{copy(language, "Bead size", "珠径")}</span>
                <div className="size-options">
                  {[6, 8, 10].map((size) => <button type="button" key={size} className={diameter === size ? "active" : ""} onClick={() => setDiameter(size)}>{size} mm</button>)}
                </div>
              </div>
            </div>

            <div className="studio-checkout">
              <div><span>{copy(language, "Current design", "当前设计")}</span><strong>{formatPrice(price, currency, language)}</strong></div>
              <button className="button button-dark" type="button" onClick={addToBag}>{copy(language, "Add design to bag", "加入购物袋")}</button>
              <button className="quiet-button" type="button" onClick={() => setToast(copy(language, "Design saved to your AURA Studio.", "设计已保存到 AURA Studio。"))}>{copy(language, "Save for later", "稍后继续")}</button>
            </div>
          </section>
        </div>
      </section>

      <section className="profile-section" id="profile">
        <div className="profile-intro reveal-block">
          <p className="overline">{copy(language, "PERSONAL EDIT", "个性化灵感")}</p>
          <h2>{copy(language, "Choose a feeling. Add your own context.", "先选一种感觉，再加入属于你的线索。")}</h2>
          <p>{copy(language, "Personal codes are prompts, never prescriptions. They exist to make choosing more interesting, not to decide who you are.", "个人代码只是灵感提示，不是替你下定义。它让选择更有趣，而不是替你决定自己是谁。")}</p>
        </div>
        <div className="profile-tool">
          <div className="mood-list" role="tablist" aria-label={copy(language, "Mood selection", "心情选择")}>
            {moodOptions.map(([english, chinese], index) => <button key={english} type="button" className={mood === index ? "active" : ""} onClick={() => setMood(index)}>{copy(language, english, chinese)}</button>)}
          </div>
          <div className="profile-result">
            <span>{copy(language, "YOUR STARTING EDIT", "你的起始灵感")}</span>
            <h3>{copy(language, moodOptions[mood][0], moodOptions[mood][1])}</h3>
            <p>{copy(language, "A mineral palette tuned for how you want to arrive today.", "一组为你今天想呈现的状态而准备的矿物色彩。")}</p>
            <div className="profile-tags"><span>{copy(language, "Style", "风格")}</span><span>{copy(language, "Birthday", "生日")}</span><span>{copy(language, "Zodiac", "星座")}</span><span>MBTI</span></div>
            <button className="text-action" type="button" onClick={() => { setSelected(["aqua", "clear", mood === 2 ? "rose" : mood === 1 ? "smoky" : "citrine"]); document.querySelector("#studio")?.scrollIntoView({ behavior: "smooth", block: "start" }); }}>{copy(language, "Use this palette in Studio", "把这组色彩带入设计器")}</button>
          </div>
        </div>
      </section>

      <section className="circle-section" id="circle">
        <div className="circle-heading reveal-block">
          <p className="overline">{copy(language, "AURA CIRCLE", "AURA 社区")}</p>
          <h2>{copy(language, "Designed by real people, not an algorithm.", "来自真实的人，而不是算法。")}</h2>
          <p>{copy(language, "Publish a design when you choose. Explore others with credit, kindness and the freedom to make it your own.", "在你愿意时公开作品。带着署名、善意和自由，探索他人的灵感，再做成自己的版本。")}</p>
        </div>
        <div className="circle-grid">
          {communityDesigns.map((design) => (
            <article className="community-piece" key={design.name}>
              <div className="community-bracelet" aria-hidden="true">
                <span className="community-cord" />
                {Array.from({ length: 15 }, (_, index) => {
                  const stone = stones.find((item) => item.id === design.stones[index % design.stones.length]);
                  return <span className={`community-bead tone-${stone?.tone ?? "clear"}`} key={index} style={{ "--community-angle": `${index * 24}deg` } as CSSProperties} />;
                })}
              </div>
              <div className="community-copy"><span>{copy(language, "Designed by", "设计来自")} {design.by}</span><h3>{design.name}</h3><p>{design.likes} {copy(language, "appreciations", "次喜欢")}</p></div>
              <button className="quiet-button" type="button" onClick={() => useCommunityDesign(design.stones)}>{copy(language, "Make it mine", "复刻灵感")}</button>
            </article>
          ))}
        </div>
      </section>

      <section className="closing-section">
        <p className="overline">{copy(language, "MATERIAL, MADE PERSONAL", "让材质成为你的表达")}</p>
        <h2>{copy(language, "Begin with one stone.", "从一颗晶石开始。")}</h2>
        <a className="button button-light" href="#studio">{copy(language, "Create in AURA Studio", "进入 AURA Studio")}</a>
      </section>

      <footer>
        <a className="brand" href="#top"><span className="brand-mark" aria-hidden="true">A</span><span>AURA</span></a>
        <p>{copy(language, "Global crystal design, made personal.", "为全世界设计的个性化水晶。")}</p>
        <span>© 2026 AURA</span>
      </footer>

      <button className={`bag-backdrop ${bagOpen ? "visible" : ""}`} type="button" aria-label={copy(language, "Close bag", "关闭购物袋")} onClick={() => setBagOpen(false)} />
      <aside className={`bag-drawer ${bagOpen ? "open" : ""}`} role="dialog" aria-modal="true" aria-labelledby="bag-title" aria-hidden={!bagOpen}>
        <div className="bag-header">
          <div>
            <p className="overline">{copy(language, "AURA STUDIO", "AURA 工作室")}</p>
            <h2 id="bag-title">{copy(language, "Your bag", "你的购物袋")}</h2>
          </div>
          <button type="button" onClick={() => setBagOpen(false)} aria-label={copy(language, "Close bag", "关闭购物袋")}>×</button>
        </div>

        <div className="bag-items">
          {bag.length === 0 ? (
            <div className="bag-empty">
              <p>{copy(language, "Your bag is waiting for a design.", "购物袋还在等待你的设计。")}</p>
              <button className="text-action" type="button" onClick={() => { setBagOpen(false); document.querySelector("#studio")?.scrollIntoView({ behavior: "smooth" }); }}>
                {copy(language, "Create a bracelet", "开始设计手串")}
              </button>
            </div>
          ) : bag.map((item, itemIndex) => {
            const itemStones = item.stoneIds.map((id) => stones.find((stone) => stone.id === id)).filter((stone): stone is Stone => Boolean(stone));
            return (
              <article className="bag-item" key={item.id}>
                <div className="bag-item-orbs" aria-hidden="true">
                  {itemStones.map((stone) => <span className={`stone-orb tone-${stone.tone}`} key={stone.id} />)}
                </div>
                <div className="bag-item-copy">
                  <strong>{copy(language, `Custom bracelet ${itemIndex + 1}`, `定制手串 ${itemIndex + 1}`)}</strong>
                  <span>{itemStones.map((stone) => copy(language, stone.name, stone.nameZh)).join(" · ")}</span>
                  <small>{item.wrist} cm · {item.diameter} mm</small>
                </div>
                <div className="bag-item-actions">
                  <strong>{formatPrice(item.priceUsd, currency, language)}</strong>
                  <button type="button" onClick={() => setBag((items) => items.filter((entry) => entry.id !== item.id))}>{copy(language, "Remove", "移除")}</button>
                </div>
              </article>
            );
          })}
        </div>

        {bag.length > 0 && (
          <div className="bag-summary">
            <div><span>{copy(language, "Subtotal", "商品小计")}</span><strong>{formatPrice(bagSubtotal, currency, language)}</strong></div>
            <p>{copy(language, "Delivery and taxes are calculated at checkout.", "运费与税费将在结账时计算。")}</p>
            <button className="button button-dark" type="button" onClick={() => setToast(copy(language, "Checkout integration is the next step.", "下一步将接入正式结账流程。"))}>{copy(language, "Continue to checkout", "继续结账")}</button>
          </div>
        )}
      </aside>

      <div className={`toast ${toast ? "visible" : ""}`} role="status" aria-live="polite">{toast}</div>
    </main>
  );
}
