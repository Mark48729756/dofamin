"use strict";
const $=i=>document.getElementById(i),esc=s=>String(s).replace(/[&<>"']/g,c=>({"&":"&amp;","<":"&lt;",">":"&gt;",'"':"&quot;","'":"&#39;"}[c]));
const ico=n=>`<svg class="i" aria-hidden="true"><use href="#${n}"/></svg>`;
let S={model:{status:"none"},sessions:[],home:""},cur=null,draft={dir:"",mode:"auto",effort:"medium",computer:false},files=[],queue={},fresh=new Set(),drafts={};
let sec="chat";const secOf=s=>s.dir?"code":"chat";
const mem=(k,v)=>{try{if(v===undefined)return localStorage.getItem(k)||"";localStorage.setItem(k,v)}catch{return""}};
async function api(name,body){
  const r=await fetch("api/"+name,{method:body?"POST":"GET",headers:{"X-Dofamin":"1",...(body?{"Content-Type":"application/json"}:{})},body:body&&JSON.stringify(body)});
  const j=await r.json().catch(()=>null);if(!r.ok)throw new Error(j?.error||"Приложение не ответило");return j}
const base=p=>p.split(/[\\/]/).filter(Boolean).pop()||p;

/* подсветка: режем исходный текст на куски и экранируем каждый */
const KW=new Set("abstract and as assert async await break case catch chan class const continue def default defer del do echo elif else end enum esac except export extends extern false False fi final finally fn for foreach from func function global go goto if impl implements import in include interface is lambda let local loop match mod module mut namespace new nil None nonlocal not null of or package pass private protected pub public raise range return select self static struct super switch then this throw trait true True try type typedef typeof undefined union unsafe use using var virtual void volatile where while with yield int float double bool boolean char string str byte long short unsigned select from where insert into update delete create table join on group by order limit values set".split(" "));
function hl(src,lang){lang=(lang||"").toLowerCase();if(src.length>40000||/^(text|txt|md|markdown|diff|log|код)?$/.test(lang))return esc(src);
  const hash=/^(py|python|sh|bash|zsh|shell|ruby|rb|yaml|yml|toml|ini|conf|make|makefile|dockerfile|r|perl|powershell|ps1|cmake)$/.test(lang),dash=/^(sql|lua|haskell|hs)$/.test(lang),tag=/^(html|xml|svg|vue)$/.test(lang),json=lang==="json";
  const cm=tag?"<!--[\\s\\S]*?-->":hash?"#[^\\n]*":dash?"--[^\\n]*":"\\/\\/[^\\n]*|\\/\\*[\\s\\S]*?\\*\\/";
  const re=new RegExp(`(${cm})|("""[\\s\\S]*?"""|\'\'\'[\\s\\S]*?\'\'\'|"(?:\\\\.|[^"\\\\\\n])*"|'(?:\\\\.|[^'\\\\\\n])*'|\`(?:\\\\.|[^\`\\\\])*\`)|(\\b\\d[\\w.]*)|([\\p{L}_$][\\p{L}\\p{N}_$]*)(?=(\\s*\\()?)`,"gu");
  let o="",at=0;for(const m of src.matchAll(re)){let k=m[1]?"k3":m[2]?(json&&/^\s*:/.test(src.slice(m.index+m[0].length,m.index+m[0].length+4))?"k5":"k2"):m[3]?"k4":tag?(/<\/?$/.test(src.slice(Math.max(0,m.index-2),m.index))?"k1":""):KW.has(m[4])||lang==="sql"&&KW.has(m[4].toLowerCase())?"k1":m[5]?"k5":"";
    if(!k)continue;o+=esc(src.slice(at,m.index))+`<span class="${k}">${esc(m[0])}</span>`;at=m.index+m[0].length}
  return o+esc(src.slice(at))}
/* разметка: сначала экранируем, потом добавляем только свои теги */
function inline(s){const keep=[];s=s.replace(/`([^`\n]+)`/g,(_,c)=>`\u0001${keep.push(`<code>${esc(c)}</code>`)-1}\u0001`).replace(MATH,(a,b,c,d,f)=>{const t=b||c||d||f;return f&&!mathy(f)?a:`\u0001${keep.push(TEX(t))-1}\u0001`});
  s=esc(s).replace(/\*\*([^*\n]+)\*\*/g,"<strong>$1</strong>").replace(/(^|[\s(])\*([^*\s][^*\n]*)\*/g,"$1<em>$2</em>").replace(/\[([^\]\n]+)\]\((https?:\/\/[^\s)]+)\)/g,'<a href="$2" target="_blank" rel="noopener noreferrer">$1</a>');
  return s.replace(/\u0001(\d+)\u0001/g,(_,i)=>keep[i])}
const cap=s=>s[0].toUpperCase()+s.slice(1);
function md(src){const L=src.replace(/\r/g,"").replace(/\u0001/g,"").split("\n"),out=[];let i=0;const sp=/^\s*(```|#{1,6}\s|[-*+]\s|\d+[.)]\s|>|\|)/;
  while(i<L.length){const l=L[i];let m;if(!l.trim()){i++;continue}
    if(m=l.match(/^\s*```\s*([\w+#.-]*)/)){const b=[];i++;while(i<L.length&&!/^\s*```\s*$/.test(L[i]))b.push(L[i++]);i++;out.push(`<div class="pre"><header><span>${esc(m[1]||"код")}</span><span>${/^(html|svg)$/i.test(m[1])||!m[1]&&/^\s*(<!doctype html|<svg)/i.test(b[0]||"")?'<button type="button" data-view>Посмотреть</button>':""}<button type="button" data-get="${esc(m[1]||"")}">Скачать</button><button type="button" data-copy>Копировать</button></span></header><pre><code>${hl(b.join("\n"),m[1])}</code></pre></div>`);continue}
    if(m=l.match(/^\s*(#{1,6})\s+(.*)/)){const h=Math.min(4,m[1].length+1);out.push(`<h${h}>${inline(m[2])}</h${h}>`);i++;continue}
    if(/^\s*([-*_])(\s*\1){2,}\s*$/.test(l)){out.push("<hr>");i++;continue}
    if(/^\s*(\$\$|\\\[)\s*$/.test(l)){const b=[];i++;while(i<L.length&&!/^\s*(\$\$|\\\])\s*$/.test(L[i]))b.push(L[i++]);i++;const t=b.join(" ").trim();if(t)out.push(formulas(/\\begin/.test(t)?[t]:b.map(x=>x.replace(/\\\\\s*$/,"").trim()).filter(Boolean)));continue}
    if(lineOf(l)!==null&&(!bare(l)||bare(L[i+1]||"")||bare(L[i-1]||""))){const b=[];for(;;){let j=i;while(j<L.length&&!L[j].trim())j++;const f=j<L.length?lineOf(L[j]):null;if(f===null)break;b.push(f);i=j+1}out.push(formulas(b));continue}
    if(m=l.match(/^\s*(?:\*\*)?(Ответ|Итог|Итого|Вывод|Answer)(?:\*\*)?\s*:(?:\*\*)?\s*(\S.*)$/)){i++;const t=m[2].replace(/^\*\*([^*]+)\*\*$/,"$1"),e=t.replace(/[.]$/,"");out.push(`<div class="ans"><small>${m[1]}</small><div>${lineOf(e)!==null?TEX(lineOf(e)):inline(cap(t))}</div></div>`);continue}
    if(m=l.match(/^\s*(?:>\s*)?(?:\*\*)?(Важно|Внимание|Осторожно|Совет|Подсказка|Заметка|Примечание)(?:\*\*)?\s*:(?:\*\*)?\s*(\S.*)$/)){i++;out.push(`<div class="tip${/Важно|Внимание|Осторожно/.test(m[1])?" w":""}"><b>${m[1]}</b>${inline(cap(m[2]))}</div>`);continue}
    if(/^\s*>/.test(l)){const b=[];while(i<L.length&&/^\s*>/.test(L[i]))b.push(L[i++].replace(/^\s*>\s?/,""));out.push(`<blockquote>${b.map(inline).join("<br>")}</blockquote>`);continue}
    if(/^\s*\|/.test(l)&&/^\s*\|?[\s:|-]+$/.test(L[i+1]||"")){const cs=r=>r.trim().replace(/^\||\|$/g,"").split("|").map(c=>inline(c.trim()));let t=`<tr>${cs(l).map(c=>`<th>${c}</th>`).join("")}</tr>`;i+=2;while(i<L.length&&/^\s*\|/.test(L[i]))t+=`<tr>${cs(L[i++]).map(c=>`<td>${c}</td>`).join("")}</tr>`;out.push(`<div class="tb"><table>${t}</table></div>`);continue}
    if(m=l.match(/^\s*([-*+]|\d+[.)])\s+/)){const num=/\d/.test(m[1]),re=num?/^\s*\d+[.)]\s+/:/^\s*[-*+]\s+/,b=[];while(i<L.length){if(re.test(L[i])&&(!b.length||L[i].search(/\S/)<l.search(/\S/)+2))b.push(L[i].replace(re,""));else if(/^\s{2,}\S/.test(L[i])&&b.length&&!/^\s*```/.test(L[i]))b[b.length-1]+="\n"+L[i].trim();else break;i++}
      const T=b.map(x=>x.match(/^\*\*([^*\n]+?)[:.]?\*\*\s*[:.—–-]?\s*(\S[^\n]*)$/)),body=x=>{const[a,...r]=x.split("\n");return inline(a)+(r.some(y=>/^([-*+]|\d+[.)])\s/.test(y))?md(r.join("\n")):r.map(y=>"<br>"+inline(y)).join(""))};
      if(!num&&b.length>2&&T.every(t=>t&&t[2].length<240)){out.push(`<div class="cards">${T.map(t=>`<div><b>${inline(t[1])}</b><span>${inline(cap(t[2]))}</span></div>`).join("")}</div>`);continue}
      if(num){const n=parseInt(m[1]);out.push(`<ol class="steps" start="${n}" style="counter-reset:n ${n-1}">${b.map((x,j)=>`<li>${T[j]?`<b>${inline(T[j][1])}</b><br>${inline(T[j][2])}`:body(x)}</li>`).join("")}</ol>`);continue}
      out.push(`<ul>${b.map(x=>{const c=x.match(/^\[([ xXхХ])\]\s+/);return c?`<li class="ch${c[1]===" "?"":" on"}">${body(x.slice(c[0].length))}</li>`:`<li>${body(x)}</li>`}).join("")}</ul>`);continue}
    const p=[l];i++;while(i<L.length&&L[i].trim()&&!sp.test(L[i])&&!(lineOf(L[i])!==null&&(!bare(L[i])||bare(L[i+1]||"")))&&!/^\s*(\*\*)?(Ответ|Итог|Итого|Вывод|Важно|Внимание|Совет|Примечание|Заметка)(\*\*)?\s*:/.test(L[i])&&!/^\s*(\$\$|\\\[)/.test(L[i]))p.push(L[i++]);out.push(`<p>${p.map(inline).join("<br>")}</p>`)}
  return out.join("")}

/* снимки экрана: заголовок запроса обязателен, поэтому берём их сами, а не через src */
const pics=new Map();
const pic=n=>{if(!pics.has(n))pics.set(n,fetch("api/shot?name="+encodeURIComponent(n),{headers:{"X-Dofamin":"1"}}).then(r=>{if(!r.ok)throw 0;return r.blob()}).then(b=>URL.createObjectURL(b)).catch(()=>""));return pics.get(n)};
function fill(root){root.querySelectorAll("img[data-shot]").forEach(async im=>{const n=im.dataset.shot;im.removeAttribute("data-shot");const u=await pic(n);if(u)im.src=u;else(im.closest(".shot")||im).remove()})}
const zoom=src=>{if(src){$("dzi").src=src;$("dz").showModal()}};$("dz").onclick=()=>$("dz").close();

/* записи разговора */
const NAME={list_files:["dir","Смотрю папку","Посмотрел папку"],read_file:["read_file","Читаю","Прочитал"],search:["search","Ищу","Поискал"],check:["shield","Проверяю запуск","Проверил запуск"],web_search:["globe","Ищу в интернете","Искал в интернете"],edit_file:["edit_file","Правка","Изменил"],write_file:["edit_file","Новый текст файла","Записал"],append_file:["edit_file","Продолжение файла","Дописал"],run:["run","Команда","Выполнил команду"],
  screen:["pc","Смотрю на экран","Посмотрел на экран"],click:["mouse","Нажимаю","Нажал"],type_text:["edit_file","Печатаю","Напечатал"],press:["run","Нажимаю клавиши","Нажал клавиши"],scroll:["mouse","Прокручиваю","Прокрутил"],open_app:["pc","Открываю","Открыл"],drag:["mouse","Перетаскиваю","Перетащил"],wait:["pc","Жду","Подождал"]};
const DESK=["screen","click","type_text","press","scroll","open_app","drag","wait"],isDesk=x=>DESK.includes(x.tool);
const clock=t=>{if(!t)return"";const d=new Date(t),h=d.toLocaleTimeString(Lang.on?"en":"ru",{hour:"2-digit",minute:"2-digit"});return new Date().toDateString()===d.toDateString()?h:d.toLocaleDateString(Lang.on?"en":"ru",{day:"numeric",month:"short"})+", "+h};
const actb=(a,ic,t)=>`<button type="button" data-act="${a}" aria-label="${t}" title="${t}">${ico(ic)}</button>`;
function html(x){
  if(x.kind==="user"){const f=(x.files||[]).map(n=>/\.(png|jpe?g)$/i.test(n)&&x.img?"":`<span>${ico("read_file")}<b>${esc(n)}</b></span>`).join("");
    return(f||x.img?`<div class="fl">${x.img?`<img data-shot="${esc(x.img)}" alt="Приложенная картинка">`:""}${f}</div>`:"")+(x.text?`<div class="bub">${esc(x.text)}</div>`:"")+`<div class="act"><time>${clock(x.time)}</time>${actb("again","again","Спросить ещё раз")}${actb("edit","edit_file","Изменить")}${actb("copy","copy","Копировать")}</div>`}
  if(x.kind==="text")return`<div class="t">${md(x.text||"")}</div><div class="act">${actb("copy","copy","Копировать")}</div>`;
  if(x.kind==="think")return`<details class="th"><summary>Ход мыслей</summary><div>${esc(x.text||"")}</div></details>`;
  if(x.kind==="more")return x.state==="wait"?`<div class="goon"><p>${esc(x.text)}</p><button type="button" class="b p" data-goon>Дальше</button></div>`:"";
  if(x.kind==="error")return`<div class="er ${x.text==="Остановлено"?"s":""}" role="alert">${esc(x.text)}</div>`;
  const[ic,now,done]=NAME[x.tool]||["run",x.tool,x.tool],ask=x.state==="ask",run=x.tool==="run",desk=isDesk(x),one=(x.arg||"").split("\n")[0];
  const n=x.add||x.del?`<span class="n"><i>+${x.add||0}</i> <s>−${x.del||0}</s></span>`:"",st={refused:"Отказано",error:run?"С ошибкой":"Не вышло",run:"Выполняю",undone:"Отменено"}[x.state]||"";
  const head=`${ico(ic)}<span>${x.state==="done"?done:now}</span><span class="a">${ask&&run?"":esc(one)}</span>${n}<span class="st">${st}</span>`;
  const shot=x.img?`<div class="shot"><img data-shot="${esc(x.img)}" alt="Снимок экрана">${x.x||x.y?`<i style="left:${+x.x/10}%;top:${+x.y/10}%"></i>`:""}</div>`:"";
  const body=(run&&x.arg||x.tool==="type_text"&&one!==x.arg?`<pre class="c">${esc(x.arg)}</pre>`:"")+(x.diff?.length?`<pre class="d">${x.diff.map(d=>`<span class="${{"+":"p","-":"q"}[d.s]||"e"}">${esc(d.s)} ${esc(d.t)}</span>`).join("")}</pre>`:"")+shot+(x.links?.length?`<div class="src">${x.links.map(l=>`<a href="${esc(/^https?:/.test(l.url)?l.url:"#")}" target="_blank" rel="noopener noreferrer">${ico("globe")}<span><b>${esc(l.title)}</b><small>${esc(l.host)}</small></span></a>`).join("")}</div>`:"")+(x.out?`<pre>${esc(x.out)}</pre>`:"")+(x.need?`<button type="button" class="b p un" data-need>Поставить ${esc(x.need)}</button>`:"")+(x.undo?`<button type="button" class="b un" data-undo>Вернуть как было</button>`:"");
  if(ask&&desk)return`<div class="h">${head}</div>${body}<div class="askb desk"><p>Разрешить управлять компьютером?</p><button class="b" data-a="no">Отказать</button><button class="b" data-a="yes">Только этот шаг</button><button class="b p" data-a="always">До конца задачи</button><span class="st" style="flex-basis:100%">Дофамин увидит экран и сможет нажимать и печатать в любых программах. Остановить можно в любой момент: ${S.esc?"нажми Esc в любой программе":"открой это окно и нажми Esc"}.</span></div>`;
  if(ask){const edit=/_file$/.test(x.tool)&&x.tool!=="read_file"&&x.tool!=="list_files";
    return`<div class="h">${head}</div>${body}<div class="askb">${x.why?`<p class="w">${run?"Осторожно: ":""}${esc(x.why)}</p>`:x.outer?'<p class="w">Это вне папки проекта. Проверь путь.</p>':""}<p>${run?"Выполнить эту команду?":edit?"Внести эту правку?":"Разрешить посмотреть?"}</p><button class="b" data-a="no">Отказать</button>${edit&&!x.outer?'<button class="b" data-a="always">Спрашивать только опасное</button>':""}<button class="b p" data-a="yes">Разрешить</button></div>`}
  return body?`<details${x.need||x.diff||x.state==="error"&&run?" open":""}><summary>${head}</summary>${body}</details>`:`<div class="h">${head}</div>`}
const cls=x=>x.kind==="tool"?"tool"+(x.state==="error"||x.state==="refused"?" bad":""):"m "+x.kind;
let els=[],grps=new Map(),sig="";
function paint(i,keep){const x=cur.items[i];let e=els[i];if(!e)e=els[i]=document.createElement("div");
  const was=keep&&e.querySelector("details")?.open;e.className=cls(x);e.dataset.i=i;e.innerHTML=html(x);if(x.kind==="text"&&cur.running&&i===cur.items.length-1)flower(e.querySelector(".t"),cur.id+i);if(was)e.querySelector("details")?.setAttribute("open","");fill(e)}
/* шаги подряд сворачиваются в одну строку, вопросы остаются на виду */
const plural=(n,a,b,c)=>n+" "+(n%10===1&&n%100!==11?a:n%10>1&&n%10<5&&(n%100<12||n%100>14)?b:c);
function sum(l){const xs=l.map(i=>cur.items[i]),t=xs.filter(x=>x.kind==="tool"),live=xs.at(-1);
  if(cur.running&&l.at(-1)===cur.items.length-1&&live.kind==="tool"&&live.state==="run")return[(NAME[live.tool]||["",live.tool])[1]+(live.arg?" "+live.arg.split("\n")[0]:"")+"…",0];
  if(!t.length)return["Ход мыслей",0];
  const by=f=>t.filter(f),names=l=>[...new Set(l.map(x=>base(x.arg||"")))],p=[],run=by(x=>x.tool==="run"),rd=names(by(x=>x.tool==="read_file")),ed=names(by(x=>/^(edit|write|append)_file$/.test(x.tool)&&x.state==="done")),lk=by(x=>x.tool==="search"||x.tool==="list_files"),dk=by(isDesk);
  const wb=by(x=>x.tool==="web_search");if(wb.length)p.push(wb.some(x=>x.state==="done")?"искал в интернете":"интернет не ответил");const kk=by(x=>x.tool==="check");if(kk.length)p.push(kk.at(-1).state==="done"?"проверил запуск":"нашёл ошибку при запуске");if(rd.length)p.push(rd.length===1?"прочитал "+rd[0]:"прочитал "+plural(rd.length,"файл","файла","файлов"));if(lk.length)p.push("посмотрел проект");
  if(ed.length)p.push(ed.length===1?"изменил "+ed[0]:"изменил "+plural(ed.length,"файл","файла","файлов"));if(run.length)p.push(run.length===1?"выполнил команду":"выполнил "+plural(run.length,"команду","команды","команд"));
  if(dk.length)p.push("сделал "+plural(dk.length,"шаг","шага","шагов")+" на экране");const s=p.join(", ")||(t.some(x=>x.state==="undone")?"правка отменена":"правка не внесена");
  return[s[0].toUpperCase()+s.slice(1),by(x=>x.state==="error"||x.state==="refused").length]}
function arrange(){const box=$("items"),want=[];let g=null;
  cur?.items.forEach((x,i)=>{if((x.kind==="tool"&&x.state!=="ask"&&!x.need)||x.kind==="think"){if(!g)want.push(g=[]);g.push(i)}else{g=null;want.push(i)}});
  const now=JSON.stringify(want);
  if(now!==sig){sig=now;const top=want.map(w=>{if(!Array.isArray(w))return els[w];let e=grps.get(w[0]);if(!e){e=document.createElement("details");e.className="grp";e.innerHTML='<summary></summary><div class="gb"></div>';grps.set(w[0],e)}
      const gb=e.lastChild,l=w.map(i=>els[i]);if(l.length!==gb.children.length||l.some((x,i)=>gb.children[i]!==x))gb.replaceChildren(...l);return e});
    top.forEach((e,i)=>{if(box.children[i]!==e)box.insertBefore(e,box.children[i]||null)});while(box.children.length>top.length)box.lastChild.remove()}
  for(const w of want)if(Array.isArray(w)){const e=grps.get(w[0]),[t,bad]=sum(w),on=t.endsWith("…"),im=w.map(i=>cur.items[i].img).filter(Boolean).slice(-3),k=t+bad+im;if(e.k===k)continue;e.k=k;
      e.firstChild.innerHTML=`<span${on?' class="sh"':""}>${esc(t)}</span>${bad?`<em>${bad===1&&w.length===1?"не вышло":bad+" не вышло"}</em>`:""}${ico("chev").replace('"i"','"i ch"')}${im.map(n=>`<img data-shot="${esc(n)}" alt="">`).join("")}`;fill(e.firstChild)}
  const kids=[...box.children];kids.forEach((e,i)=>e.classList.toggle("last",!cur.running&&i>=kids.length-1&&e.classList.contains("text")))}
/* итог: что изменилось за последнюю просьбу */
function changed(){const b=$("chg"),l=[];if(cur&&!cur.running)for(let i=cur.items.length-1;i>=0&&cur.items[i].kind!=="user";i--)if(cur.items[i].undo)l.push(i);
  const xs=l.map(i=>cur.items[i]),n=new Set(xs.map(x=>x.arg)).size,k=l.join()+cur?.id;b.hidden=!l.length;if(!l.length||b.k===k)return;b.k=k;b.l=l;
  b.innerHTML=`<span>${n===1?"Изменил "+esc(base(xs[0].arg)):"Изменил "+plural(n,"файл","файла","файлов")}</span><span class="n"><i>+${xs.reduce((a,x)=>a+(x.add||0),0)}</i> <s>−${xs.reduce((a,x)=>a+(x.del||0),0)}</s></span>${xs.some(x=>/\.py$/i.test(x.arg))?`<button type="button" class="b p" data-c="run">Запустить</button>`:""}<button type="button" class="b" data-c="see">Показать</button><button type="button" class="b" data-c="undo">Вернуть как было</button>`}
$("chg").onclick=guardLater(async e=>{const c=e.target.closest("button")?.dataset.c,b=$("chg");if(c==="see")go(b.l.at(-1));if(c==="run"){const l=b.l.map(i=>cur.items[i].arg).filter(x=>/\.py$/i.test(x)),f=l.find(x=>/(^|[\\/])(main|game|app|bot)\.py$/i.test(x))||l[0];await api("launch",{id:cur.id,text:f});note("Запустил "+base(f)+". Окно появится через пару секунд")}if(c==="undo"){for(const i of[...b.l])await api("undo",{id:cur.id,item:i});note("Вернул файлы как были")}});
function go(i){const el=els[i],g=el.closest(".grp");if(g)g.open=true;el.querySelector("details")?.setAttribute("open","");el.scrollIntoView({block:"center",behavior:"smooth"})}
const near=()=>{const l=$("log");return l.scrollHeight-l.scrollTop-l.clientHeight<110},down=()=>{$("log").scrollTop=1e9;jump()};
function jump(){const b=$("downb"),on=!near()&&!!cur?.items.length;b.hidden=!on;b.classList.toggle("run",!!cur?.running);const k=cur?.running?"dots":"down";if(b.k!==k){b.k=k;b.innerHTML=ico(k)}}
$("log").addEventListener("scroll",jump,{passive:true});$("downb").onclick=()=>$("log").scrollTo({top:1e9,behavior:"smooth"});
let dirty=new Set(),raf=0;
function later(i){dirty.add(i);if(!raf)raf=requestAnimationFrame(()=>{raf=0;const s=near();for(const k of dirty)if(cur?.items[k])paint(k,true);dirty.clear();wait();if(s)down();else jump()})}
function wait(){const l=cur?.items.at(-1),on=!!cur?.running&&!cur.waiting&&!(l?.kind==="text"&&l.text);$("wait").hidden=!on;changed();if(wait.k!==sec){wait.k=sec;$("wait").firstChild.innerHTML=signSVG(sec)}$("waitt").textContent=l?.kind==="think"?"Рассуждаю":l?.kind==="tool"&&l.state==="run"?"Работаю":"Думаю"}
function all(){els=[];grps.clear();sig="";$("items").replaceChildren();cur?.items.forEach((_,i)=>paint(i));arrange();wait();down()}

/* общий вид */
const dot=s=>s.waiting?["","Ждёт твоего решения"]:s.running?["run","Работает"]:fresh.has(s.id)?["new","Есть новый ответ"]:null;
function side(){const l=S.sessions.filter(s=>secOf(s)===sec),g=new Map();
  for(const b of $("sw").children){const k=b.dataset.sec,d=k===sec?null:S.sessions.filter(s=>secOf(s)===k).map(dot).filter(Boolean).sort((a,b)=>a[0].length-b[0].length)[0],t=d?`<span class="dot ${d[0]}" title="${d[1]}"></span>`:"";b.setAttribute("aria-pressed",k===sec);if(b.k!==t){b.k=t;b.querySelector(".dot")?.remove();b.insertAdjacentHTML("beforeend",t)}}
  for(const s of l){const k=s.pin?"\u0001":s.dir;if(!g.has(k))g.set(k,[]);g.get(k).push(s)}
  const order=[...g.keys()].sort((a,b)=>(b==="\u0001")-(a==="\u0001")||(a==="")-(b===""));
  const list=$("list"),h=order.map(k=>(k?`<h3 title="${esc(k)}">${k==="\u0001"?"Закреплённые":k?esc(base(k)):"Чаты"}</h3>`:"")+g.get(k).map(s=>{const d=dot(s);return`<li data-s="${s.id}" class="${cur?.id===s.id?"on":""}"><button class="o" data-id="${s.id}" title="${esc(s.title)}"><span>${esc(s.title)}</span></button>${d?`<span class="dot ${d[0]}" title="${d[1]}"></span>`:""}<button class="x" data-more="${s.id}" aria-label="Действия с чатом «${esc(s.title)}»">${ico("dots")}</button></li>`}).join("")).join("")||`<p>${sec==="code"?"Здесь появятся задачи по проектам":"Здесь появятся твои чаты"}</p>`;
  if(side.h===h)return;const same=side.sec===sec,at=new Map([...list.querySelectorAll("li")].map(e=>[e.dataset.s,e.getBoundingClientRect().top]));list.innerHTML=h;
  if(side.h&&!same)move(list,[{opacity:0,transform:`translateX(${sec==="code"?14:-14}px)`},{opacity:1,transform:"none"}],260);
  else if(side.h)for(const e of list.querySelectorAll("li")){const y=at.get(e.dataset.s),d=y===undefined?0:y-e.getBoundingClientRect().top;if(y===undefined)rise(e,-8,260);else if(Math.abs(d)>1)move(e,[{transform:`translateY(${d}px)`},{transform:"none"}],300)}
  side.h=h;side.sec=sec}
/* панель справа */
function info(){if(!cur)return;const ed=new Map(),t=cur.items.filter(x=>x.kind==="tool");let last={};
  cur.items.forEach((x,i)=>{if(/^(edit|write|append)_file$/.test(x.tool)&&x.state==="done"){const o=ed.get(x.arg)||{add:0,del:0};ed.set(x.arg,{i,add:o.add+(x.add||0),del:o.del+(x.del||0)})}});
  const h=`<section><h3>Доступ</h3>${!cur.dir&&!S.computer?"<p>Только разговор</p>":""}${cur.dir?`<button data-i="folder" title="${esc(cur.dir)}">${ico("dir")}<span>${esc(cur.dir)}</span></button>`:""}${S.computer?`<button data-i="desk">${ico("mouse")}<span>Управление ПК</span><small>${cur.computer?"включено":"выключено"}</small></button>`:""}</section>
<section><h3>Изменённые файлы</h3>${[...ed].map(([n,o])=>`<button data-go="${o.i}" title="${esc(n)}">${ico("read_file")}<span>${esc(n)}</span><span class="n"><i>+${o.add}</i> <s>−${o.del}</s></span></button>`).join("")||"<p>Пока нет</p>"}</section>
<section><h3>Шаги</h3>${t.slice(-6).map(x=>{const n=NAME[x.tool]||["run",x.tool,x.tool];return`<button data-go="${cur.items.indexOf(x)}">${ico(n[0])}<span>${esc((x.state==="done"?n[2]:n[1])+" "+(x.arg||"").split("\n")[0])}</span>${{ask:"<small>ждёт</small>",run:"<small>идёт</small>",error:"<small>не вышло</small>",refused:"<small>отказ</small>"}[x.state]||""}</button>`}).join("")||"<p>Пока нет</p>"}${t.length>6?`<p>Всего: ${t.length}</p>`:""}</section>`;
  if(info.k!==h){info.k=h;$("info").innerHTML=h}}
$("info").onclick=guardLater(async e=>{const b=e.target.closest("button");if(!b)return;if(b.dataset.i==="folder")return api("folder",{id:cur.id});if(b.dataset.i==="desk")return flip("computer");go(+b.dataset.go)});
function guardLater(f){return(...a)=>guard(f)(...a)}
const MODE={full:"Полный доступ",auto:"Спрашивать опасное",ask:"Спрашивать всё",plan:"Только план"},MICO={full:"bolt",auto:"shield",ask:"edit_file",plan:"read_file"},MSUB={full:"Делает всё сам, спросит только перед стиранием диска",auto:"Обычное делает сам, об опасном спросит",ask:"Каждая команда и правка с разрешения",plan:"Ничего не меняет, только предлагает"};
/* последние чаты под полем ввода на старте */
function recent(){const l=document.body.classList.contains("home")?S.sessions.filter(s=>secOf(s)===sec).sort((a,b)=>!!b.waiting-!!a.waiting).slice(0,3):[],h=l.map(s=>`<button type="button" data-id="${s.id}">${ico("chat")}${s.waiting?"<em>Ждёт тебя</em>":s.running?"<em>Работает</em>":""}<span>${esc(s.title)}</span></button>`).join("");if(recent.k!==h){recent.k=h;$("rec").innerHTML=h}}
$("rec").onclick=guardLater(async e=>{const b=e.target.closest("button");if(b)await show(b.dataset.id)});
function ui(){const v=cur||draft,m=S.model,home=!cur||!cur.items.length,flipped=document.body.classList.contains("home")!==home,cold=/none|error|download/.test(m.status),load=m.status==="loading";document.body.classList.toggle("home",home);if(document.body.classList.contains("cold")!==cold){document.body.classList.toggle("cold",cold);size()}$("hi").hidden=!home;Sign.set({kind:sec,shown:home});
  document.body.classList.toggle("code",sec==="code");$("hil").setAttribute("aria-label",sec==="code"?"Dopamine Code":"Dopamine Chat");$("newt").textContent=sec==="code"?"Новая задача":"Новый чат";$("dir1").hidden=sec!=="code";
  $("hello").classList.toggle("sh",load);$("hello").textContent=load?(m.label||"Просыпаюсь")+"…":v.dir?`Что сделаем в «${base(v.dir)}»?`:sec==="code"?"Какой проект откроем?":"О чём поговорим?";
  $("hiw").textContent=S.prefs?.name?`Привет, ${S.prefs.name}!`:"Привет!";$("title").textContent=cur?.title||"";document.title=cur?.title?cur.title+" · Дофамин":"Дофамин";
  $("dirn").textContent=v.dir?base(v.dir):"Выбрать проект";$("desk").hidden=!S.computer||!v.computer;$("net").setAttribute("aria-pressed",!S.prefs?.noweb);$("net").dataset.tip=S.prefs?.noweb?"Поиск в интернете выключен":"Ищет в интернете, когда нужно";$("dir1").title=v.dir||"Выбрать папку проекта";$("dir1").disabled=!!cur;
  $("mode").hidden=!v.dir;$("mode").firstChild.textContent=MODE[v.mode]||MODE.auto;$("model").children[0].textContent=S.prefs?.model==="prometium"?"Прометий":"Lithium";$("model").children[1].textContent=EFF[v.effort]?.[0]||"";
  $("q").placeholder=home?(sec==="code"?"Опиши, что нужно сделать":"Спроси что угодно"):cur?.running?"Напиши следующее, отправлю, когда закончит":"Ответить";
  const run=!!cur?.running,has=!!$("q").value.trim()||files.length>0,stop=run&&!has;if($("go").k!==stop){$("go").k=stop;$("go").innerHTML=ico(stop?"stop":"up");grow($("go").firstChild)}$("go").classList.toggle("pend",pend);$("go").setAttribute("aria-label",stop?"Остановить":run?"Отправить следом":"Отправить");$("go").disabled=!stop&&(m.status!=="ready"&&!load||!has);
  ats();info();recent();
  $("mst").textContent={none:"Модель не скачана",download:"Скачиваю модель",loading:"Модель загружается",ready:"Модель готова",error:"Модель не работает"}[m.status];wait();
  const y=$("form").getBoundingClientRect().top;if(flipped&&ui.y){move($("form"),[{transform:`translateY(${ui.y-y}px)`},{transform:"none"}],460);if(home)rise($("hi"),16,420)}ui.y=y;window.onlook?.()}
/* модель живёт только на этом ПК: выбирать нечего, можно лишь скачать её один раз */
let setupKey="",pace=[];
const gb=(n,t)=>t<1e9?Math.round(n/1e6)+" МБ":(n/1e9).toFixed(2).replace(".",",")+" ГБ";
function left(m){const t=performance.now();if(pace.length&&(pace.at(-1)[1]>m.have||pace.total!==m.total))pace=[];pace.total=m.total;pace.push([t,m.have]);while(t-pace[0][0]>12000)pace.shift();
  const v=(m.have-pace[0][1])/(t-pace[0][0])*1000;if(t-pace[0][0]<2500||!(v>0))return"";const s=(m.total-m.have)/v;return s<60?"меньше минуты":s<5400?"ещё "+plural(Math.ceil(s/60),"минута","минуты","минут"):"ещё около "+Math.round(s/3600)+" ч"}
function setup(){const m=S.model,b=$("setup"),k=m.status+(m.label||"")+(m.error||"");b.hidden=m.status==="ready";b.classList.toggle("ld",m.status==="loading");
  Sign.set(m.status==="ready"?{done:1}:m.status==="download"&&/модель/.test(m.label)?{done:m.total>0?m.have/m.total*.98:0,spin:.5}:m.status==="error"?{spin:.12}:{done:0,spin:m.status==="none"?.3:.9});
  if(m.status==="download"){if(setupKey!==k)b.innerHTML=`<h2>${esc(m.label)}</h2><p>Только в первый раз. Можно закрыть окно, потом продолжу с этого же места.</p><progress></progress><div class="pr"><span></span><span></span></div><button type="button" class="b" style="margin-top:16px" data-s="cancel">Пауза</button>`;
    const p=b.querySelector("progress"),[x,y]=b.querySelectorAll(".pr span");p.max=m.total;p.value=m.have;x.textContent=`${gb(m.have,m.total)} из ${gb(m.total,m.total)}`;y.textContent=left.now=left(m)}
  else if(setupKey!==k){if(m.status==="loading")b.innerHTML=`<p class="sh">${esc(m.label||"Просыпаюсь")}…</p>`;
    else{const pause=/остановлено/.test(m.error||"");b.innerHTML=m.status==="error"?`<h2>${pause?"Загрузка на паузе":"Модель не запустилась"}</h2>${pause?"<p>Скачанное сохранено.</p>":`<p class="err" role="alert">${esc(m.error[0].toUpperCase()+m.error.slice(1))}</p>`}<button type="button" class="b p big" data-s="local">${pause?"Продолжить":"Попробовать ещё раз"}</button>`
      :`<h2>Осталось скачать модель</h2><p>Lithium работает прямо на этом компьютере, без лимитов. Нужно около 3 ГБ, один раз.</p><button type="button" class="b p big" data-s="local">Скачать</button>`}}
  if(setupKey!==k&&!b.hidden)rise(b,8,300);setupKey=k;Intro(S)}
const CARE="";
const note=(t,bad)=>{if($("note").textContent!==t)rise($("note"),4,260);$("note").textContent=t;$("note").classList.toggle("bad",!!bad);$("note").classList.toggle("tip",t!==CARE);clearTimeout(note.t);if(t!==CARE)note.t=setTimeout(()=>note(CARE),6000)};
function guard(f){return async(...a)=>{try{await f(...a)}catch(e){note(e.message,true)}}}

const slot=()=>cur?.id||"new-"+sec;
const jot=()=>{const v=$("q").value;if(v)drafts[slot()]=v;else delete drafts[slot()];mem("drafts",JSON.stringify(drafts))};
async function show(id,keep){const k=show.n=(show.n||0)+1,s=id?await api("session?id="+encodeURIComponent(id)):null;if(k!==show.n)return;if(!keep){jot();pend=false}fresh.delete(id);cur=s;if(cur){sec=secOf(cur);mem("sec",sec)}mem("cur",id||"");document.body.classList.remove("menu");if(matchMedia("(max-width:1120px)").matches)document.body.classList.remove("info");$("q").value=keep?$("q").value:drafts[slot()]||"";side();all();size();ui();if(!keep&&cur)rise($("items"),8,260);if(matchMedia("(pointer:fine)").matches)$("q").focus()}
let born="";
async function refresh(){S=await api("state");if(born&&born!==S.version)return location.reload();born=S.version;$("ver").textContent="Версия "+S.version;if(!cur&&mem("sec")==="code"){sec="code";draft.dir=draft.dir||lastDir()}const id=cur?.id||mem("cur"),first=!refresh.done;if(first){refresh.done=true;try{drafts=JSON.parse(mem("drafts")||"{}")}catch{}}if(S.prefs?.lang)Lang.set(S.prefs.lang);side();setup();if(id&&S.sessions.some(s=>s.id===id))await show(id,!first);else if(!cur){if(first)$("q").value=drafts[slot()]||"";size();ui()}else await show(null);if(first)setTimeout(()=>document.body.classList.remove("still"),60)}
/* пока модель просыпается, сообщение можно отправить заранее */
let pend=false;
const waits=new Set();
function head(h){const i=S.sessions.findIndex(s=>s.id===h.id),was=i>=0&&S.sessions[i].running;if(i>=0)S.sessions.splice(i,1);S.sessions.push(h);S.sessions.sort((a,b)=>b.updated-a.updated);
  if(cur?.id===h.id)Object.assign(cur,h);const end=was&&!h.running,need=h.waiting&&!waits.has(h.id);h.waiting?waits.add(h.id):waits.delete(h.id);if((need||end&&!queue[h.id])&&!h.computer&&(document.hidden||!document.hasFocus()))api("ping",{text:(need?"Жду твоего решения: ":"Готово: ")+h.title}).catch(()=>{});if(end&&(cur?.id!==h.id||document.hidden))fresh.add(h.id);side();if(cur?.id===h.id)arrange();ui();if(end)next(h.id)}
/* очередь: написанное во время работы уходит, когда Дофамин закончит */
function next(id){const n=queue[id];if(!n)return;delete queue[id];if(cur?.id===id&&cur.items.at(-1)?.kind==="error"){$("q").value=n.text;files=n.files;size();ui();$("q").focus();return}guard(api)("send",{id,...n});ui()}
document.addEventListener("visibilitychange",()=>{if(!document.hidden&&cur&&fresh.delete(cur.id))side()});
function event(e){
  if(e.t==="prefs"){S.prefs=e.prefs;ui()}
  else if(e.t==="model"){S.model=e.model;setup();const go=pend&&e.model.status==="ready";if(e.model.status!=="loading")pend=false;ui();if(go)send()}
  else if(e.t==="head")head(e.head);
  else if(e.t==="gone"){S.sessions=S.sessions.filter(s=>s.id!==e.id);if(cur?.id===e.id)guard(show)(null);else side()}
  else if(cur&&e.id===cur.id){
    if(e.t==="cut"){cur.items.length=e.i;els.length=e.i;for(const k of [...grps.keys()])if(k>=e.i)grps.delete(k);arrange();ui()}
    if(e.t==="item"){cur.items[e.i]=e.item;const s=near()||e.item.kind==="user",nu=!els[e.i],ask=e.item.state==="ask"&&!els[e.i]?.querySelector(".askb");paint(e.i,true);arrange();ui();if(s)down();else jump();if(nu||ask)rise(els[e.i],nu&&e.item.kind==="user"?22:10)}
    else if(e.t==="add"&&cur.items[e.i]){cur.items[e.i].text=(cur.items[e.i].text||"")+e.d;later(e.i)}}}
async function listen(){for(;;){try{
    const r=await fetch("api/events",{headers:{"X-Dofamin":"1"}}),rd=r.body.getReader(),dec=new TextDecoder();let buf="",q=[],ok=false;
    for(;;){const{done,value}=await rd.read();if(done)break;buf+=dec.decode(value,{stream:true});const p=buf.split("\n");buf=p.pop();
      for(const l of p){const e=JSON.parse(l);if(e.t==="hi"){await refresh();ok=true}else if(ok&&e.t)event(e)}}
  }catch{}
  $("mst").textContent="Нет связи с приложением";$("go").disabled=true;await new Promise(r=>setTimeout(r,1500))}}

/* действия */
const send=guard(async()=>{const t=$("q").value.trim(),f=files;if(!t&&!f.length||!/ready|loading/.test(S.model.status))return;
  {const m=t.match(/^\/(?:запомни|remember)\s+([\s\S]+)/i);if(m){await api("prefs",{about:[S.prefs.about,m[1]].filter(Boolean).join("\n")});$("q").value="";jot();size();ui();return note("Запомнил. Поправить можно в настройках")}}
  if(S.model.status==="loading"){pend=!pend;note(pend?"Отправлю, как только проснусь":CARE);return ui()}
  if(cur?.running){const o=queue[cur.id];queue[cur.id]={text:o?o.text+"\n"+t:t,files:o?[...o.files,...f]:f};files=[];$("q").value="";jot();size();ui();return}
  if(!cur&&sec==="code"&&!draft.dir){note("Сначала выбери папку проекта",true);return pick()}
  if(!cur){const s=await api("new",{dir:draft.dir});await api("set",{id:s.id,mode:draft.mode,effort:draft.effort,computer:draft.computer});delete drafts["new-"+sec];await show(s.id,true)}
  await api("send",{id:cur.id,text:t,files:f});files=[];$("q").value="";jot();size();mem("cur",cur.id);ui()});
/* вложения */
function ats(){const q=cur&&queue[cur.id],h=files.map((f,i)=>`<span class="at">${ico(f.data?"pc":"read_file")}<b>${esc(f.name)}</b><button type="button" data-f="${i}" aria-label="Убрать ${esc(f.name)}">${ico("x")}</button></span>`).join("")+(q?`<span class="at" style="max-width:100%">${ico("again")}<b>Следом: ${esc(q.text||q.files.map(f=>f.name).join(", "))}</b><button type="button" data-q aria-label="Убрать из очереди">${ico("x")}</button></span>`:"");if(ats.k!==h){ats.k=h;$("ats").innerHTML=h}}
$("ats").onclick=e=>{const b=e.target.closest("button");if(!b)return;if("q"in b.dataset)delete queue[cur.id];else files.splice(+b.dataset.f,1);ui()};
const add=guard(async l=>{for(const f of l){if(/^image\//.test(f.type)){if(files.some(x=>x.data))throw new Error("За раз можно приложить одну картинку");
      const bm=await createImageBitmap(f).catch(()=>{throw new Error("Не могу открыть картинку «"+f.name+"»")}),k=Math.min(1,1600/Math.max(bm.width,bm.height)),c=document.createElement("canvas");c.width=Math.max(1,bm.width*k);c.height=Math.max(1,bm.height*k);const x=c.getContext("2d");x.fillStyle="#fff";x.fillRect(0,0,c.width,c.height);x.drawImage(bm,0,0,c.width,c.height);
      files.push({name:(f.name||"картинка").replace(/\.\w+$/,"")+".jpg",data:c.toDataURL("image/jpeg",.88).split(",")[1]})}
    else{if(f.size>1e6)throw new Error("«"+f.name+"» слишком большой. Текстовые файлы до 1 МБ");const t=await f.text();if(/\u0000|\ufffd/.test(t))throw new Error("«"+f.name+"» не текст и не картинка, прочитать не смогу");files.push({name:f.name,text:t})}ui()}$("q").focus()});
$("file").onchange=()=>{const l=[...$("file").files];$("file").value="";add(l)};
$("q").addEventListener("paste",e=>{const l=[...e.clipboardData.files];if(l.length){e.preventDefault();add(l)}});
for(const t of["dragover","dragleave","drop"])document.addEventListener(t,e=>{if(![...e.dataTransfer.types].includes("Files"))return;e.preventDefault();document.body.classList.toggle("drop",t==="dragover");if(t==="drop")add([...e.dataTransfer.files])});
/* всплывающее меню */
let popEl=null;const shut=()=>{popEl?.remove();popEl=null;$("model").setAttribute("aria-expanded","false")};
function pop(at,items,over){const had=!!popEl;shut();const p=popEl=document.createElement("div");p.className="pop";p.setAttribute("role","menu");
  for(const[ic,t,f,o={}]of items){const b=document.createElement("button");b.type="button";b.setAttribute("role","menuitem");b.innerHTML=ico(ic)+`<b>${esc(t)}</b>${o.small?`<small>${esc(o.small)}</small>`:""}`;if(o.del)b.className="del";b.onclick=e=>{e.stopPropagation();shut();f()};p.append(b)}
  (document.querySelector("dialog[open]")||document.body).append(p);const r=at.getBoundingClientRect(),w=p.offsetWidth,h=p.offsetHeight;p.style.left=Math.max(6,Math.min(r.left,innerWidth-w-6))+"px";p.style.top=(over||r.bottom+h+8>innerHeight?Math.max(6,r.top-h-6):r.bottom+6)+"px";if(!had){const up=parseFloat(p.style.top)<r.top;p.style.transformOrigin=up?"20% 100%":"20% 0";move(p,[{opacity:0,transform:`translateY(${up?6:-6}px) scale(.97)`},{opacity:1,transform:"none"}],170)}return p}
/* свои подсказки вместо браузерных: title забираем при первом наведении */
{const h=document.createElement("div");h.id="hint";h.setAttribute("role","tooltip");document.body.append(h);let t=0,on=null;const off=()=>{clearTimeout(t);on=null;h.classList.remove("on")};
  document.addEventListener("pointerover",e=>{const b=e.target.closest?.("[title],[data-tip]");if(b===on)return;off();if(!b||e.pointerType==="touch")return;if(b.title){if(b.tagName!=="IFRAME")b.dataset.tip=b.title;b.removeAttribute("title")}if(!b.dataset.tip)return;on=b;
    t=setTimeout(()=>{if(!b.isConnected||popEl)return;(b.closest("dialog")||document.body).append(h);h.textContent=b.dataset.tip;const r=b.getBoundingClientRect(),w=h.offsetWidth,q=h.offsetHeight;h.style.left=Math.max(6,Math.min(r.left+r.width/2-w/2,innerWidth-w-6))+"px";h.style.top=(r.bottom+q+10>innerHeight?r.top-q-6:r.bottom+6)+"px";h.classList.add("on")},480)});
  for(const k of["pointerdown","wheel","keydown","blur"])addEventListener(k,off,true)}
/* печать, сохранение и просмотр кода страницы тут ни к чему */
addEventListener("keydown",e=>{if((e.ctrlKey||e.metaKey)&&!e.altKey&&/^Key[SPU]$/.test(e.code)&&!e.shiftKey||e.key==="F7"||e.key==="F3"){e.preventDefault()}},true);
/* правая кнопка: своё меню вместо браузерного */
const paste=guard(async f=>{let t;try{t=await navigator.clipboard.readText()}catch{throw new Error("Вставить можно клавишами Ctrl+V")}f.focus();if(t)document.execCommand("insertText",false,t)});
document.addEventListener("contextmenu",e=>{e.preventDefault();const T=e.target,f=T.closest("textarea,input:not([type=file])"),li=T.closest("#list li[data-s]"),a=T.closest("a[href]"),sel=String(getSelection()).trim(),msg=T.closest(".bub,.t"),x=e.clientX,y=e.clientY,at={getBoundingClientRect:()=>({left:x,right:x,top:y-4,bottom:y-4})},put=t=>navigator.clipboard.writeText(t);let l=[];
  if(f){const s=f.value.slice(f.selectionStart,f.selectionEnd);if(s)l.push(["cut","Вырезать",guard(async()=>{await put(s);f.focus();document.execCommand("delete")})],["copy","Копировать",()=>put(s)]);l.push(["paste","Вставить",()=>paste(f)]);if(f.value)l.push(["all","Выделить всё",()=>{f.focus();f.select()}])}
  else if(li){const s=S.sessions.find(s=>s.id===li.dataset.s);if(s)return chatMenu(at,s)}
  else{if(sel)l.push(["copy","Копировать",()=>put(sel)]);if(a)l.push(["copy","Копировать ссылку",()=>put(a.href)]);const b=!sel&&msg?.parentElement.querySelector("[data-act=copy]");if(b)l.push(["copy","Копировать сообщение",()=>b.click()])}
  if(l.length)pop(at,l);else shut()});
$("items").addEventListener("click",guardLater(async e=>{const b=e.target.closest("[data-goon]");if(b){b.disabled=true;try{await api("more",{id:cur.id})}catch(x){b.disabled=false;throw x}}}));
/* модель и уровень рассуждения: уровень запоминается для новых чатов */
const EFF={low:["Низкий","Отвечает сразу"],medium:["Средний","Недолго думает над сложным"],high:["Высокий","Думает дольше обычного"],max:["Максимальный","Для самых сложных задач"]};
if(EFF[mem("effort")])draft.effort=mem("effort");if(MODE[mem("mode")])draft.mode=mem("mode");
const effort=guard(async k=>{mem("effort",k);draft.effort=k;if(cur){cur.effort=k;ui();await api("set",{id:cur.id,effort:k})}else ui()});
function models(deep){const at=$("model"),v=cur||draft,own=S.model.own||S.model.status!=="ready",p=pop(at,[],true);p.getAnimations().forEach(a=>a.cancel());move(p,[{opacity:0},{opacity:1}],150);const ck=`<span class="ck">${ico("ok")}</span>`;p.model=true;at.setAttribute("aria-expanded","true");
  const add=(to,h,f,dis)=>{const b=document.createElement("button");b.type="button";b.setAttribute("role","menuitem");b.innerHTML=h;b.disabled=!!dis;if(f)b.onclick=e=>{e.stopPropagation();f(b)};to.append(b);return b};
  const free=e=>{e.style.left=e.style.top="6px"},place=(e,x,y)=>{e.style.left=Math.max(6,Math.min(x,innerWidth-e.offsetWidth-6))+"px";e.style.top=Math.max(6,Math.min(y,innerHeight-e.offsetHeight-6))+"px"};
  const pm=S.prefs?.model==="prometium",sw=v=>guard(async()=>{shut();if((v==="prometium")!==pm){await api("prefs",{model:v});S.prefs.model=v;ui();note(v?"Прометий: своя модель с нуля, только для разговора. Скачается около 330 МБ":"Lithium")}})();add(p,`<b>Lithium</b>${!pm?ck:"<small>умная, для кода и учёбы</small>"}`,()=>sw(""));add(p,`<b>Прометий</b>${pm?ck:"<small>своя, с нуля, только болтать</small>"}`,()=>sw("prometium"));p.append(document.createElement("hr"));
  let sub=null;const open=focus=>{if(!sub){sub=document.createElement("div");sub.className="pop sub";sub.setAttribute("role","menu");sub.innerHTML="<p>Чем выше уровень, тем тщательнее ответ, но тем дольше его ждать.</p>";
      for(const[k,[n,d]]of Object.entries(EFF)){const b=add(sub,`<b>${n}</b>${k==="medium"?"<em>По умолчанию</em>":""}${v.effort===k?ck:""}`,()=>{shut();effort(k)});b.title=d;b.dataset.e=k}
      p.append(sub);free(sub);const r=p.getBoundingClientRect(),w=sub.offsetWidth,x=r.right+6+w<=innerWidth?r.right+4:r.left-w-4;place(sub,x,r.bottom-sub.offsetHeight);if(x<6)place(sub,r.left,r.top-sub.offsetHeight-4);rise(sub,6,170);row.classList.add("on")}if(focus)sub.querySelector(`[data-e=${v.effort}]`)?.focus()};
  const row=add(p,`<b>Уровень рассуждения</b><small>${EFF[v.effort]?.[0]||""}</small>${ico("next")}`,()=>open(true));row.onpointerenter=e=>{if(e.pointerType==="mouse")open()};
  free(p);const r=at.getBoundingClientRect();place(p,r.right-p.offsetWidth,r.top-p.offsetHeight-6);if(deep)open(true)}
document.addEventListener("pointerdown",e=>{if(popEl&&!popEl.contains(e.target))shut()},true);
const chatMenu=(at,s)=>pop(at,[["pin",s.pin?"Открепить":"Закрепить",guard(()=>api("rename",{id:s.id,pin:!s.pin}))],["edit_file","Переименовать",()=>{$("nn").value=s.title;$("dn").showModal();$("nn").select();$("nf").onsubmit=$("nok").onclick=guard(async e=>{e.preventDefault();$("dn").close();await api("rename",{id:s.id,text:$("nn").value})})}],["save","Скачать переписку",guard(()=>save(s.id))],["bin","Удалить",()=>erase(s),{del:true}]]);
async function save(id){const s=cur?.id===id?cur:await api("session?id="+encodeURIComponent(id)),o=["# "+s.title,s.dir&&"Проект: "+s.dir];
  for(const x of s.items){if(x.kind==="user")o.push("## Ты\n\n"+(x.files?.length?"Файлы: "+x.files.join(", ")+"\n\n":"")+(x.text||""));else if(x.kind==="text")o.push("## Дофамин\n\n"+x.text);else if(x.kind==="tool"&&x.state==="done")o.push("*"+(NAME[x.tool]||["","",x.tool])[2]+": "+(x.arg||"").split("\n")[0]+"*")}
  const a=document.createElement("a");a.href=URL.createObjectURL(new Blob([o.filter(Boolean).join("\n\n")+"\n"],{type:"text/markdown"}));a.download=s.title.replace(/[\\/:*?"<>|]/g," ").trim().slice(0,60)+".md";a.click();setTimeout(()=>URL.revokeObjectURL(a.href),5000)}
const erase=s=>{$("dxt").textContent=`«${s.title}» удалится навсегда. Файлы проекта останутся.`;$("xok").onclick=guard(async()=>{$("dx").close();await api("delete",{id:s.id})});$("dx").showModal()};
/* команды через / */
const setMode=v=>{if(!(cur||draft).dir)return note("Сначала открой проект",true);guard(async()=>{if(cur){cur.mode=v;ui();await api("set",{id:cur.id,mode:v})}else{draft.mode=v;ui()}if(v!=="plan")mem("mode",v)})()};
const cmds=()=>[["new","Начать заново","plus",()=>$("new").click()],["chat","Перейти в чат","chat",()=>$("sw").children[0].click()],["code","Перейти в код","code",()=>$("sw").children[1].click()],["project","Открыть проект","dir",()=>pick()],["file","Приложить файл или картинку","clip",()=>$("file").click()],S.computer&&["screen","Управлять компьютером","mouse",()=>flip("computer")],["effort","Уровень рассуждения","bulb",()=>models(true),"рассуждение"],
  ["full","Полный доступ","bolt",()=>full()],["auto","Спрашивать только опасное","shield",()=>setMode("auto")],["ask","Спрашивать обо всём","edit_file",()=>setMode("ask")],["plan","Только план, без правок","read_file",()=>setMode("plan")],["net","Поиск в интернете: включить или выключить","globe",()=>$("net").click(),"интернет"],
  (cur||draft).dir&&["init","Изучить проект и записать правила в DOFAMIN.md","read_file",()=>{$("q").value="Изучи проект и создай файл DOFAMIN.md: что это за проект, как его запускать и проверять, какие в нём правила. Коротко, до 40 строк.";send()}],
  cur&&["again","Переспросить последнее","again",()=>{const i=cur.items.findLastIndex(x=>x.kind==="user");if(i>=0)redo(i,cur.items[i].text)}],cur&&["save","Скачать переписку","save",guard(()=>save(cur.id))],["remember","Запомнить обо мне","pin",()=>{$("q").value="/запомни ";$("q").focus()},"запомни"],["commands","Свои команды","run",()=>own()],["snow","Снег: включить или выключить","flake",()=>$("snowb").click(),"снег"],["snowman","Слепить снеговика","flake",()=>Snow.build(),"снеговик"],["settings","Настройки","gear",()=>settings()],
  ...SK.map(k=>[k[0],"Скилл: "+k[1],k[2],()=>skill(k),SKE[k[0]][0]]),...(S.prefs?.commands||[]).map(c=>[c.name,c.text.replace(/\s+/g," ").slice(0,60),"bulb",()=>{$("q").value=c.text;size();$("q").focus()}])].filter(Boolean);
const SKE={"игра":["game","Write the game in Python with pygame as a single file that runs right away. Required: a window, keyboard controls, a score, a losing state and restart on space, 60 frames per second. Do not load images, draw with shapes. Check that it starts."],
"сайт":["site","Make the page as a single index.html file: styles and script inside, no external libraries. It must look good on a phone and on a computer, with a large heading, a clear button and even spacing. Write real copy, not placeholder text."],
"бот":["bot","Write a Telegram bot in Python with aiogram 3 as a single file bot.py. Read the token from the BOT_TOKEN environment variable and never put it in the code. Add /start with buttons and a reply to unknown messages. At the end say where to get the token and how to run the bot."],
"почини":["fix","Find the cause of the bug. First read the file and run it or the tests, then fix one cause with edit_file and check again. Do not rewrite what works. At the end say in one sentence what was wrong."],
"объясни":["explain","Explain it so a school student understands: one main idea, a real-life example and a short example on the topic. No hard words; if one is unavoidable, explain it at once. End with one question to check understanding."],
"задача":["solve","Solve it step by step. First write what is given and what to find. Put each formula on its own line in $$…$$. Check the answer by substitution. End with a line “Answer: …”."],
"текст":["polish","Fix the mistakes and make the text clearer and shorter, keep the meaning and my tone. Give the finished text first, then a list of up to three main edits."],
"план":["steps","Make a short plan: 4–7 steps, each with a clear result and how long it takes. Mark what can be done today. Do not start until I say so."]};
/* скиллы: готовые правила под задачу, уходят вместе с сообщением */
const SK=[["игра","Игра","bolt","Напиши игру на Python с pygame одним файлом, чтобы запускалась сразу. Обязательно: окно, управление с клавиатуры, счёт, проигрыш и перезапуск по пробелу, 60 кадров в секунду. Картинки не подключай, рисуй фигурами. Сначала напиши рабочую основу, потом дописывай уровни и красоту. В конце коротко скажи, как играть."],
["сайт","Сайт","globe","Сделай страницу одним файлом index.html: стили и скрипт внутри, без внешних библиотек. Она должна хорошо смотреться на телефоне и на компьютере, с крупным заголовком, понятной кнопкой и аккуратными отступами. Тексты пиши настоящие, без «lorem ipsum»."],
["бот","Телеграм-бот","chat","Напиши бота для Telegram на Python с библиотекой aiogram 3 одним файлом bot.py. Токен бери из переменной окружения BOT_TOKEN, в код его не вписывай. Сделай /start с кнопками и ответ на непонятные сообщения. В конце напиши, где взять токен и как запустить."],
["почини","Починить код","shield","Найди причину ошибки. Сначала прочитай нужный файл и запусти его или тесты, потом исправь одну причину через edit_file и проверь снова. Не переписывай то, что работает. В конце скажи одной фразой, что было не так."],
["объясни","Объяснить просто","bulb","Объясни так, чтобы понял школьник: одна главная мысль, пример из жизни и короткий пример по теме. Без сложных слов, а если без них никак, сразу расшифруй. В конце задай один вопрос, чтобы проверить, понял ли я."],
["задача","Решить задачу","ok","Реши по шагам. Сначала выпиши, что дано и что найти. Каждую формулу пиши на отдельной строке в $$…$$. Проверь ответ подстановкой. В конце строка «Ответ: …»."],
["текст","Улучшить текст","edit_file","Исправь ошибки и сделай текст яснее и короче, сохрани смысл и мой тон. Сначала дай готовый текст, потом списком до трёх главных правок."],
["план","План по шагам","read_file","Составь короткий план: 4–7 шагов, у каждого понятный результат и сколько времени займёт. Отметь, что можно сделать уже сегодня. Не начинай делать, пока я не скажу."]];
const skill=k=>{const f="Скилл «"+k[1]+"»";files=files.filter(x=>!x.name.startsWith("Скилл "));files.push({name:f,text:Lang.on?SKE[k[0]][1]:k[3]});ui();$("q").focus()};
const skills=()=>{const p=pop($("plus1"),SK.map(k=>[k[2],k[1],()=>skill(k),{small:"/"+(Lang.on?SKE[k[0]][0]:k[0])}]),true)};
let slashI=0;
function slash(){const v=$("q").value,m=v.match(/^\/([^\s/]*)$/);if(!m){if(popEl?.slash)shut();return}const f=m[1].toLowerCase(),l=cmds().filter(c=>c[0].startsWith(f)||c[4]?.startsWith(f)||f&&c[1].toLowerCase().includes(f));if(!l.length){if(popEl?.slash)shut();return}
  const p=pop($("q").closest(".box"),l.map(c=>[c[2],c[1],()=>{$("q").value="";size();c[3]();ui()},{small:"/"+(Lang.on&&/[а-я]/.test(c[4]||"")?c[0]:Lang.on&&c[4]||c[4]&&/[а-я]/.test(c[4])&&c[4]||c[0])}]),true);p.slash=true;slashI=Math.min(slashI,l.length-1);p.children[slashI].classList.add("on")}
/* файлы проекта через @ */
let atN=0;
async function mention(){const q=$("q"),dir=(cur||draft).dir,m=dir&&q.value.slice(0,q.selectionStart).match(/(?:^|\s)@([^\s@"]*)$/),n=++atN;if(!m){if(popEl?.at)shut();return}
  const l=await api("files?dir="+encodeURIComponent(dir)+"&q="+encodeURIComponent(m[1])).catch(()=>[]);if(n!==atN)return;if(!l.length){if(popEl?.at)shut();return}
  const p=pop(q.closest(".box"),l.map(f=>["read_file",f,()=>{const e=q.selectionStart,s=e-m[1].length-1;if(q.value.slice(s,e)!=="@"+m[1])return;const t=/\s/.test(f)?`@"${f}" `:`@${f} `;q.setRangeText(t,s,e,"end");size();ui();q.focus()}]),true);p.slash=p.at=true;slashI=0;p.children[0].classList.add("on")}
$("plus1").onclick=()=>pop($("plus1"),[["clip","Файл или картинка",()=>$("file").click()],...(sec==="code"?[["dir","Открыть проект",()=>pick()]]:[]),...(S.computer?[["mouse","Управлять компьютером",()=>flip("computer"),{small:(cur||draft).computer?"вкл":""}]]:[]),["bolt","Скиллы",()=>setTimeout(skills)],["run","Команды",()=>{$("q").value="/";$("q").focus();slash()},{small:"/"}]],true);
const redo=guard(async(i,text)=>{if(cur.running)throw new Error("Сначала останови ответ");if(S.model.status!=="ready")throw new Error("Модель ещё не готова");await api("send",{id:cur.id,text,from:i})});
const copy=async(b,t)=>{await navigator.clipboard.writeText(t);const o=b.innerHTML;b.innerHTML=ico("ok");grow(b.firstChild);setTimeout(()=>b.innerHTML=o,1400)};
const size=()=>{const q=$("q");q.style.height="auto";const h=q.scrollHeight;if(h)q.style.height=h+"px"};
$("form").onsubmit=e=>{e.preventDefault();if(cur?.running&&!$("q").value.trim()&&!files.length)guard(api)("stop",{id:cur.id});else send()};
$("q").oninput=()=>{size();ui();jot();slashI=0;slash();mention()};
$("q").onkeydown=e=>{if(popEl?.slash){const n=popEl.children.length;if(e.key==="ArrowDown"||e.key==="ArrowUp"){e.preventDefault();slashI=(slashI+(e.key==="ArrowDown"?1:n-1))%n;[...popEl.children].forEach((c,i)=>c.classList.toggle("on",i===slashI));popEl.children[slashI].scrollIntoView({block:"nearest"});return}if(e.key==="Enter"||e.key==="Tab"){e.preventDefault();popEl.children[slashI].click();return}}
  if(e.key==="ArrowUp"&&!$("q").value&&cur&&!cur.running){const i=cur.items.findLastIndex(x=>x.kind==="user");if(i>=0){e.preventDefault();edit(i)}return}
  if(e.key==="Enter"&&!e.shiftKey&&!e.isComposing){e.preventDefault();send()}};
document.addEventListener("keydown",e=>{if((e.ctrlKey||e.metaKey)&&!e.shiftKey&&!e.altKey){if(e.code==="KeyK"){e.preventDefault();if($("dk").open)$("dk").close();else palette();return}if(e.code==="KeyB"){e.preventDefault();fold();return}if(e.code==="KeyJ"){e.preventDefault();$("new").click();return}if(e.code==="KeyO"){e.preventDefault();pick();return}}
  if(e.key==="Escape"&&popEl){shut();return}if(e.key==="Escape"&&document.querySelector(".ed")){document.querySelector(".ed [data-act=no]").click();return}if(e.key==="Escape"&&!document.querySelector("dialog[open]")){document.body.classList.remove("menu");if(cur?.running)guard(api)("stop",{id:cur.id})}});
const lastDir=()=>S.sessions.find(s=>s.dir)?.dir||"";
const begin=dir=>{note(CARE);draft={dir,mode:mem("mode")||"auto",effort:draft.effort,computer:false};return show(null)};
$("new").onclick=guard(()=>begin(sec==="code"?cur?.dir||draft.dir||lastDir():""));
$("sw").onclick=guard(e=>{const k=e.target.closest("button")?.dataset.sec;if(!k||k===sec)return;jot();sec=k;mem("sec",k);cur=null;$("q").value=drafts["new-"+k]||"";return begin(k==="code"?lastDir():"")});
$("list").onclick=guard(async e=>{const b=e.target.closest("button");if(!b)return;if(b.dataset.id)return show(b.dataset.id);chatMenu(b,S.sessions.find(x=>x.id===b.dataset.more))});
$("more").onclick=()=>chatMenu($("more"),cur);$("find").onclick=()=>palette();
$("side2").onclick=()=>{const on=document.body.classList.toggle("info");if(!matchMedia("(max-width:1120px)").matches)mem("info",on?"1":"")};if(mem("info")==="1"&&!matchMedia("(max-width:1120px)").matches)document.body.classList.add("info");
const fold=()=>{if(matchMedia("(max-width:760px)").matches)return document.body.classList.toggle("menu");mem("slim",document.body.classList.toggle("slim")?"1":"")};$("fold").onclick=fold;document.body.classList.toggle("slim",mem("slim")==="1");
function edit(i){const e=els[i],x=cur.items[i];e.innerHTML=`<div class="ed"><textarea aria-label="Изменить сообщение"></textarea><div class="end"><button type="button" class="b" data-act="no">Отмена</button><button type="button" class="b p" data-act="yes">Отправить заново</button></div></div>`;const t=e.querySelector("textarea");t.value=x.text||"";t.focus();
  t.onkeydown=k=>{if(k.key==="Enter"&&!k.shiftKey&&!k.isComposing){k.preventDefault();e.querySelector("[data-act=yes]").click()}}}
$("items").onclick=guard(async e=>{if(e.target.matches?.("img")&&!e.target.closest("summary"))return zoom(e.target.src);const b=e.target.closest("button");if(!b)return;
  if("get"in b.dataset){const l=b.dataset.get.toLowerCase(),x={python:"py",py:"py",javascript:"js",js:"js",typescript:"ts",html:"html",css:"css",bash:"sh",sh:"sh",powershell:"ps1",bat:"bat",json:"json",sql:"sql",java:"java",c:"c",cpp:"cpp","c++":"cpp",go:"go",rust:"rs",csharp:"cs","c#":"cs",yaml:"yml",xml:"xml",svg:"svg",markdown:"md"}[l]||"txt",a=document.createElement("a");a.href=URL.createObjectURL(new Blob([b.closest(".pre").querySelector("code").textContent+"\n"],{type:"text/plain"}));a.download="dofamin."+x;a.click();setTimeout(()=>URL.revokeObjectURL(a.href),4000);return}
  if("copy"in b.dataset){await navigator.clipboard.writeText(b.closest(".pre").querySelector("code").textContent);b.textContent="Скопировано";setTimeout(()=>b.textContent="Копировать",1400);return}
  if("view"in b.dataset){const id=await api("preview",{text:b.closest(".pre").querySelector("code").textContent});$("vf").src="preview/"+id;$("dv").showModal();return}
  const i=+b.closest("[data-i]").dataset.i,x=cur.items[i];if("need"in b.dataset){await api("install",{id:cur.id,item:i});return note("Ставлю пакет, подожди минуту")}if("undo"in b.dataset){await api("undo",{id:cur.id,item:i});return note("Вернул файл как был")}
  switch(b.dataset.act){case"copy":return copy(b,x.text||"");case"again":return redo(i,x.text||"");case"edit":if(cur.running)throw new Error("Сначала останови ответ");return edit(i);case"no":return paint(i);case"yes":{const t=b.closest(".ed").querySelector("textarea").value.trim();if(t||x.files?.length)await redo(i,t);return}}
  b.closest(".askb").querySelectorAll("button").forEach(q=>q.disabled=true);await api("answer",{id:cur.id,ask:x.ask,ok:b.dataset.a!=="no",always:b.dataset.a==="always"})});
const flip=guard(async k=>{const v=!(cur||draft)[k];if(cur)await api("set",{id:cur.id,[k]:v});else{draft[k]=v;ui()}});$("desk").onclick=()=>flip("computer");$("model").onclick=()=>popEl?.model?shut():models();
$("mode").onclick=()=>{const v=(cur||draft).mode;const p=pop($("mode"),Object.entries(MODE).map(([k,t])=>[MICO[k],t,()=>k==="full"&&v!=="full"?full():setMode(k),{small:v===k?"сейчас":""}]),true);p.classList.add("md");[...p.children].forEach((b,i)=>{const k=Object.keys(MODE)[i],s=document.createElement("em");s.textContent=MSUB[k];b.querySelector("b").append(s)});const r=$("mode").getBoundingClientRect();p.style.top=Math.max(6,r.top-p.offsetHeight-6)+"px"};
const full=()=>{$("df2").showModal()};$("fno").onclick=()=>$("df2").close();$("fok").onclick=()=>{$("df2").close();setMode("full")};
$("net").onclick=guard(async()=>{const n=!S.prefs?.noweb;await api("prefs",{noweb:n});S.prefs.noweb=n;ui()});
$("setup").onclick=guard(async e=>{const s=e.target.closest("[data-s]")?.dataset.s;if(s==="local")await api("setup",{local:true});if(s==="cancel")await api("cancel",{})});
$("menu").onclick=()=>document.body.classList.contains("slim")&&!matchMedia("(max-width:760px)").matches?fold():document.body.classList.add("menu");document.querySelector("main").addEventListener("click",e=>{if(!e.target.closest("#menu"))document.body.classList.remove("menu")});
for(const[b,d]of[["dno","dd"],["xno","dx"],["nno","dn"],["cno","dc"],["vno","dv"]])$(b).onclick=()=>$(d).close();
/* выбор папки */
let D=null;
async function dirs(p){const n=dirs.n=(dirs.n||0)+1,d=await api("dirs?path="+encodeURIComponent(p));if(n!==dirs.n)return;D=d;$("dp").value=D.path;const join=n=>D.path.endsWith(D.sep)?D.path+n:D.path+D.sep+n;
  const rec=[...new Set(S.sessions.map(s=>s.dir).filter(Boolean))].slice(0,4);$("dr").innerHTML=[...D.drives.map(d=>[d,d]),...rec.map(r=>[r,base(r)])].map(([p,n])=>`<button class="b" data-p="${esc(p)}" title="${esc(p)}">${esc(n)}</button>`).join("");
  $("dirs").innerHTML=(D.up?`<button data-p="${esc(D.up)}">${ico("up")}Наверх</button>`:"")+(D.dirs.map(n=>`<button data-p="${esc(join(n))}">${ico("dir")}<span>${esc(n)}</span></button>`).join("")||"<p>Внутри нет папок</p>");$("dirs").scrollTop=0}
const pick=guard(async()=>{await dirs(draft.dir||S.sessions.find(s=>s.dir)?.dir||S.home).catch(()=>dirs(S.home));$("dd").showModal()});
$("dv").addEventListener("close",()=>$("vf").src="about:blank");$("dir1").onclick=pick;
$("dd").onclick=e=>{const p=e.target.closest("[data-p]")?.dataset.p;if(p)dirs(p).catch(x=>{$("dirs").innerHTML=`<p>${esc(x.message)}</p>`})};
$("df").onsubmit=e=>{e.preventDefault();dirs($("dp").value).catch(x=>{$("dirs").innerHTML=`<p>${esc(x.message)}</p>`})};
$("dok").onclick=async()=>{try{await dirs($("dp").value)}catch(x){$("dirs").innerHTML=`<p>${esc(x.message)}</p>`;return}draft={dir:D.path,mode:mem("mode")||"auto",effort:draft.effort,computer:draft.computer};const t=$("q").value;jot();sec="code";mem("sec",sec);if(t)drafts["new-code"]=t;$("dd").close();cur=null;guard(show)(null,!!t)};
/* настройки */
const theme=()=>{const t=mem("theme");if(t)document.documentElement.dataset.theme=t;else delete document.documentElement.dataset.theme;for(const b of $("theme").children)b.setAttribute("aria-pressed",b.dataset.t===t);Sign.set({})};
function settings(){const m=S.model;$("about").value=S.prefs?.about||"";$("uname").value=S.prefs?.name||"";tongue();$("ds").showModal()}
const tongue=()=>{for(const b of $("lang").children)b.setAttribute("aria-pressed",b.dataset.l===(Lang.on?"en":"ru"))};
$("lang").onclick=guard(async e=>{const l=e.target.closest("button")?.dataset.l;if(!l)return;await api("prefs",{lang:l});S.prefs.lang=l;Lang.set(l);tongue()});
$("cfg").onclick=()=>settings();$("theme").onclick=e=>{const b=e.target.closest("button");if(!b)return;mem("theme",b.dataset.t);if(document.startViewTransition&&!calm())document.startViewTransition(theme);else theme()};
$("sok").onclick=()=>$("ds").close();$("ds").addEventListener("close",guard(async()=>{const t=$("about").value.trim();const n=$("uname").value.trim();if(t!==(S.prefs?.about||"")||n!==(S.prefs?.name||""))await api("prefs",{about:t,name:n});S.prefs.name=n;ui()}));
/* свои команды */
function own(){$("ds").close();$("ce").textContent="Вызываются через / в поле сообщения.";$("cl").innerHTML=S.prefs.commands.map((c,i)=>`<div><span>/${esc(c.name)}<small>${esc(c.text)}</small></span><button type="button" data-n="${i}" aria-label="Удалить /${esc(c.name)}">${ico("bin")}</button></div>`).join("")||"<p>Пока ни одной. Сохрани просьбу, которую часто повторяешь.</p>";if(!$("dc").open)$("dc").showModal()}
const setOwn=async l=>{try{await api("prefs",{commands:l});S.prefs.commands=(await api("state")).prefs.commands;own();return true}catch(e){$("ce").textContent=e.message}};
$("scm").onclick=own;$("cl").onclick=e=>{const b=e.target.closest("button");if(b)setOwn(S.prefs.commands.filter((_,i)=>i!==+b.dataset.n))};
$("cf").onsubmit=e=>{e.preventDefault();$("cok").click()};$("cok").onclick=async()=>{if(await setOwn([...S.prefs.commands,{name:$("cn").value,text:$("ct").value}])){$("cn").value=$("ct").value="";$("cn").focus()}};
/* поиск и команды в одном окне */
let K=[],kI=0,kN=0;
function palette(){$("kq").value="";$("dk").showModal();look()}
function look(){const f=$("kq").value.trim(),low=f.toLowerCase(),n=++kN,hit=S.sessions.filter(s=>(s.title+" "+s.dir).toLowerCase().includes(low)).slice(0,f?8:6),cm=f?cmds().filter(c=>c[0].includes(low)||c[4]?.includes(low)||c[1].toLowerCase().includes(low)).slice(0,6):[];
  const row=s=>[secOf(s),s.title,s.dir?base(s.dir):"",()=>show(s.id)];let G=[[f?"Чаты":"Недавние",hit.map(row)],["Команды",cm.map(c=>[c[2],c[1],"",()=>{c[3]();ui()}])]];draw(G,f);
  if(f.length>1)setTimeout(async()=>{if(n!==kN)return;const l=await api("find?q="+encodeURIComponent(f)).catch(()=>[]);if(n!==kN||!l.length)return;const has=new Set(hit.map(s=>s.id));
    draw([...G,["В разговорах",l.filter(x=>!has.has(x.id)).map(x=>{const s=S.sessions.find(s=>s.id===x.id);return s&&[secOf(s),s.title,x.text,()=>show(s.id)]}).filter(Boolean)]],f)},160)}
function draw(G,f){K=G.flatMap(g=>g[1]);kI=0;let i=0;const mk=t=>{const k=f?t.toLowerCase().indexOf(f.toLowerCase()):-1;return k<0?esc(t):esc(t.slice(0,k))+"<mark>"+esc(t.slice(k,k+f.length))+"</mark>"+esc(t.slice(k+f.length))};
  $("kl").innerHTML=G.filter(g=>g[1].length).map(g=>`<h3>${g[0]}</h3>`+g[1].map(r=>`<button type="button" data-k="${i}" class="${i++?"":"on"}">${ico(r[0])}<span><b>${mk(r[1])}</b>${r[2]?`<small>${mk(r[2])}</small>`:""}</span></button>`).join("")).join("")||`<p>${f?"Ничего не нашлось":"Здесь появятся твои чаты"}</p>`}
const kGo=i=>{const r=K[i];if(r){$("dk").close();guard(async()=>r[3]())()}};
$("kq").oninput=look;$("kl").onclick=e=>{const b=e.target.closest("[data-k]");if(b)kGo(+b.dataset.k)};$("dk").onclick=e=>{if(e.target===$("dk"))$("dk").close()};
$("kq").onkeydown=e=>{if(e.key==="Enter"&&!e.isComposing){e.preventDefault();kGo(kI)}if((e.key==="ArrowDown"||e.key==="ArrowUp")&&K.length){e.preventDefault();kI=(kI+(e.key==="ArrowDown"?1:K.length-1))%K.length;$("kl").querySelectorAll("[data-k]").forEach((b,i)=>{b.classList.toggle("on",i===kI);if(i===kI)b.scrollIntoView({block:"nearest"})})}};
/* логотипы второго раздела грузим заранее, чтобы не мигали */
const warm=["chat","code"].map(k=>{const i=new Image();i.src=`logos/dopamine-${k}/mark.svg`;return i});
theme();ui();listen();
