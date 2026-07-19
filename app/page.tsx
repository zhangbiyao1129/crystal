"use client";

import { useEffect, useMemo, useState, type CSSProperties } from "react";
import { GeneratedWebApiClient } from "../apps/src/api/generated/web-client.mjs";
import { createWebCommerceWorkflow } from "../apps/src/api/web-commerce.mjs";

type Language = "EN" | "ZH";
type StoneId = "aqua" | "clear" | "citrine" | "rose" | "smoky" | "amethyst";

type Stone = {
  id: StoneId;
  name: string;
  nameZh: string;
  note: string;
  noteZh: string;
  price: number;
  tone: string;
};

const stones: Stone[] = [
  { id: "aqua", name: "Amazonite", nameZh: "天河石", note: "Clear direction", noteZh: "清晰与方向", price: 12, tone: "aqua" },
  { id: "clear", name: "Clear Quartz", nameZh: "白水晶", note: "Clean light", noteZh: "清透与留白", price: 10, tone: "clear" },
  { id: "citrine", name: "Citrine", nameZh: "黄水晶", note: "Warm momentum", noteZh: "行动与暖意", price: 14, tone: "citrine" },
  { id: "rose", name: "Rose Quartz", nameZh: "粉晶", note: "Soft presence", noteZh: "柔和与陪伴", price: 11, tone: "rose" },
  { id: "smoky", name: "Smoky Quartz", nameZh: "茶晶", note: "Quiet grounding", noteZh: "沉静与笃定", price: 13, tone: "smoky" },
  { id: "amethyst", name: "Amethyst", nameZh: "紫水晶", note: "Focused calm", noteZh: "专注与平静", price: 13, tone: "amethyst" },
];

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
  const [activeMenu, setActiveMenu] = useState<string | null>(null);
  const [mobileMenuOpen, setMobileMenuOpen] = useState(false);
  const [selected, setSelected] = useState<StoneId[]>(["aqua", "clear", "citrine"]);
  const [diameter, setDiameter] = useState(8);
  const [wrist, setWrist] = useState(16);
  const [mood, setMood] = useState(0);
  const [bagCount, setBagCount] = useState(0);
  const [toast, setToast] = useState("");
  const [commerceBusy, setCommerceBusy] = useState(false);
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

  const toggleStone = (id: StoneId) => {
    setSelected((current) => {
      if (current.includes(id)) {
        return current.length > 1 ? current.filter((stone) => stone !== id) : current;
      }
      return [...current.slice(-2), id];
    });
  };

  const loadCommunityDesign = (ids: string[]) => {
    setSelected(ids as StoneId[]);
    document.querySelector("#studio")?.scrollIntoView({ behavior: "smooth", block: "start" });
    setToast(copy(language, "Design loaded into your studio.", "灵感已载入设计器。"));
  };

  const addToBag = () => {
    setBagCount((count) => count + 1);
    setToast(copy(language, "Your design is in the bag.", "你的设计已加入购物袋。"));
  };

  const saveDesign = async () => {
    const apiBaseUrl = process.env.NEXT_PUBLIC_AURA_API_BASE_URL ?? "";
    if (!apiBaseUrl) {
      setToast(copy(language, "Web API is not configured yet.", "Web API 尚未配置，当前只支持本地预览。"));
      return;
    }

    setCommerceBusy(true);
    try {
      const currentPath = `${window.location.pathname}${window.location.search}${window.location.hash}`;
      const workflow = createWebCommerceWorkflow({
        client: new GeneratedWebApiClient({
          baseUrl: apiBaseUrl,
          getToken: () => undefined,
        }),
        isAuthenticated: () => false,
        router: {
          get location() {
            return currentPath;
          },
          login(returnTo: string) {
            window.location.assign(`/signin-with-chatgpt?return_to=${encodeURIComponent(returnTo)}`);
          },
          restore() {},
          restoredPath: currentPath,
        },
      });
      const result = await workflow.saveDesign({
        beadSizeMm: diameter,
        wristCm: wrist,
        items: selected.map((stoneId, position) => ({ stoneId, position })),
      });
      if (result.status === "login_required") {
        setToast(copy(language, "Sign in to save this design.", "登录后才能保存这条设计。"));
      }
    } catch (error) {
      setToast(error instanceof Error ? error.message : copy(language, "Unable to save this design.", "暂时无法保存这条设计。"));
    } finally {
      setCommerceBusy(false);
    }
  };

  const beadCount = Math.round(18 + (wrist - 15) * 1.35);
  const braceletBeads = Array.from({ length: beadCount }, (_, index) => selectedStones[index % selectedStones.length]);

  return (
    <main>
      <header className="site-header">
        <a className="brand" href="#top" aria-label="AURA home">
          <span className="brand-mark" aria-hidden="true">A</span>
          <span>AURA</span>
        </a>

        <nav className={`main-nav ${mobileMenuOpen ? "mobile-open" : ""}`} aria-label="Primary navigation">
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
              <section className={`mega-menu ${activeMenu === item.id ? "is-open" : ""}`} aria-label={item.label}>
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
          <button className="language-toggle" type="button" onClick={() => setLanguage(language === "EN" ? "ZH" : "EN")}>
            {language === "EN" ? "中文" : "EN"}
          </button>
          <button className="bag-button" type="button" onClick={() => setToast(copy(language, "Your bag is ready for checkout.", "购物袋已准备好结账。"))}>
            {copy(language, "Bag", "购物袋")} <span>{bagCount}</span>
          </button>
          <button className="mobile-menu-button" type="button" aria-expanded={mobileMenuOpen} onClick={() => setMobileMenuOpen(!mobileMenuOpen)}>
            {mobileMenuOpen ? copy(language, "Close", "关闭") : copy(language, "Menu", "菜单")}
          </button>
        </div>
      </header>

      <section className="hero" id="top">
        <img src="/lumi-hero.png" alt="AURA custom crystal bracelet in sea-green, clear and amber stones" />
        <div className="hero-shade" aria-hidden="true" />
        <div className="hero-copy">
          <p className="overline">AURA / GLOBAL CRYSTAL STUDIO</p>
          <h1>{copy(language, "Personalized crystal bracelets.", "为你的状态，定制一条水晶手串。")}</h1>
          <p className="hero-description">
            {copy(language, "Material-led design for how you dress, feel and move through the day.", "从穿搭、情绪与当下状态出发，做一条真正属于你的手串。")}
          </p>
          <div className="hero-actions">
            <a className="button button-light" href="#studio">{copy(language, "Start your design", "开始定制")}</a>
            <a className="text-action light" href="#discover">{copy(language, "Find your edit", "探索你的灵感")}</a>
          </div>
        </div>
        <a className="scroll-cue" href="#discover" aria-label="Scroll to discover">
          <span>{copy(language, "Designed for the way you are.", "按你本来的样子来设计。")}</span>
          <i aria-hidden="true" />
        </a>
      </section>

      <section className="intro-section" id="discover">
        <div className="intro-heading reveal-block">
          <p className="overline">BEYOND A MOOD BOARD</p>
          <h2>{copy(language, "An edit for the whole self.", "从完整的你，开始选择。")}</h2>
        </div>
        <div className="intro-copy reveal-block">
          <p>{copy(language, "AURA begins with material and personal taste. Use colour, outfit and mood as your first language; add birthday, zodiac or MBTI only when it feels useful.", "AURA 从材质与个人审美开始。你可以先按色彩、穿搭、心情选择；生日、星座与 MBTI 只在你想参考时出现。")}</p>
          <a className="text-action" href="#profile">{copy(language, "Explore your personal edit", "探索个性化灵感")}</a>
        </div>
      </section>

      <section className="editorial-grid" aria-label="AURA capabilities">
        <article className="editorial-panel mineral-panel">
          <p className="overline">MATERIAL FIRST</p>
          <h2>{copy(language, "No identical stones. No identical people.", "没有两颗相同的晶石，也没有两个相同的你。")}</h2>
          <div className="mineral-strata" aria-hidden="true"><span /><span /><span /><span /></div>
        </article>
        <article className="editorial-panel coral-panel">
          <p className="overline">SELF-EXPRESSION</p>
          <h2>{copy(language, "Colour is for everyone.", "色彩，本就不该被定义。")}</h2>
          <p>{copy(language, "Pride Edit celebrates self-expression through colour, without assigning an identity to anyone.", "自我表达系列以色彩庆祝不同的存在，而不替任何人定义身份。")}</p>
          <a className="text-action" href="#circle">{copy(language, "Enter Pride Edit", "进入自我表达系列")}</a>
        </article>
      </section>

      <section className="studio-section" id="studio">
        <div className="studio-heading reveal-block">
          <p className="overline">AURA STUDIO / LIVE</p>
          <h2>{copy(language, "Build it bead by bead.", "从一颗珠子，开始设计。")}</h2>
          <p>{copy(language, "Your design changes with every choice. The preview keeps pace.", "每一个选择都会即时改变设计，预览始终跟上你的想法。")}</p>
        </div>

        <div className="studio-shell">
          <section className="bracelet-stage" aria-label="Live bracelet preview">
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
              <div><span>{copy(language, "From", "起价")}</span><strong>${price}</strong></div>
            </div>
          </section>

          <section className="studio-controls" aria-label="Bracelet controls">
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
                <input type="range" min="13" max="21" step="0.5" value={wrist} onChange={(event) => setWrist(Number(event.target.value))} />
              </label>
              <div>
                <span>{copy(language, "Bead size", "珠径")}</span>
                <div className="size-options">
                  {[6, 8, 10].map((size) => <button type="button" key={size} className={diameter === size ? "active" : ""} onClick={() => setDiameter(size)}>{size} mm</button>)}
                </div>
              </div>
            </div>

            <div className="studio-checkout">
              <div><span>{copy(language, "Current design", "当前设计")}</span><strong>${price}</strong></div>
              <button className="button button-dark" type="button" onClick={addToBag}>{copy(language, "Add design to bag", "加入购物袋")}</button>
              <button className="quiet-button" type="button" disabled={commerceBusy} onClick={saveDesign}>{commerceBusy ? copy(language, "Saving...", "保存中...") : copy(language, "Save for later", "稍后继续")}</button>
            </div>
          </section>
        </div>
      </section>

      <section className="profile-section" id="profile">
        <div className="profile-intro reveal-block">
          <p className="overline">PERSONAL EDIT</p>
          <h2>{copy(language, "Choose a feeling. Add your own context.", "先选一种感觉，再加入属于你的线索。")}</h2>
          <p>{copy(language, "Personal codes are prompts, never prescriptions. They exist to make choosing more interesting, not to decide who you are.", "个人代码只是灵感提示，不是替你下定义。它让选择更有趣，而不是替你决定自己是谁。")}</p>
        </div>
        <div className="profile-tool">
          <div className="mood-list" role="tablist" aria-label="Mood selection">
            {moodOptions.map(([english, chinese], index) => <button key={english} type="button" className={mood === index ? "active" : ""} onClick={() => setMood(index)}>{copy(language, english, chinese)}</button>)}
          </div>
          <div className="profile-result">
            <span>{copy(language, "YOUR STARTING EDIT", "你的起始灵感")}</span>
            <h3>{copy(language, moodOptions[mood][0], moodOptions[mood][1])}</h3>
            <p>{copy(language, "A mineral palette tuned for how you want to arrive today.", "一组为你今天想呈现的状态而准备的矿物色彩。")}</p>
            <div className="profile-tags"><span>Style</span><span>{copy(language, "Birthday", "生日")}</span><span>Zodiac</span><span>MBTI</span></div>
            <button className="text-action" type="button" onClick={() => { setSelected(["aqua", "clear", mood === 2 ? "rose" : mood === 1 ? "smoky" : "citrine"]); document.querySelector("#studio")?.scrollIntoView({ behavior: "smooth", block: "start" }); }}>{copy(language, "Use this palette in Studio", "把这组色彩带入设计器")}</button>
          </div>
        </div>
      </section>

      <section className="circle-section" id="circle">
        <div className="circle-heading reveal-block">
          <p className="overline">AURA CIRCLE</p>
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
              <button className="quiet-button" type="button" onClick={() => loadCommunityDesign(design.stones)}>{copy(language, "Make it mine", "复刻灵感")}</button>
            </article>
          ))}
        </div>
      </section>

      <section className="closing-section">
        <p className="overline">MATERIAL, MADE PERSONAL</p>
        <h2>{copy(language, "Begin with one stone.", "从一颗晶石开始。")}</h2>
        <a className="button button-light" href="#studio">{copy(language, "Create in AURA Studio", "进入 AURA Studio")}</a>
      </section>

      <footer>
        <a className="brand" href="#top"><span className="brand-mark" aria-hidden="true">A</span><span>AURA</span></a>
        <p>{copy(language, "Global crystal design, made personal.", "为全世界设计的个性化水晶。")}</p>
        <span>© 2026 AURA</span>
      </footer>

      <div className={`toast ${toast ? "visible" : ""}`} role="status" aria-live="polite">{toast}</div>
    </main>
  );
}
