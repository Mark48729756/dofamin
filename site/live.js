"use strict";
/* Всё движение окна: короткие переходы и знак из частиц. При «меньше движения» в системе выключается целиком. */
const calm=()=>matchMedia("(prefers-reduced-motion:reduce)").matches;
const move=(e,k,ms=240,o)=>e&&!calm()&&!document.hidden?e.animate(k,{duration:ms,easing:"cubic-bezier(.2,.8,.2,1)",...o}):null;
const rise=(e,y=10,ms=320)=>move(e,[{opacity:0,transform:`translateY(${y}px)`},{opacity:1,transform:"none"}],ms);
const grow=(e,k=.6,ms=220)=>move(e,[{opacity:0,transform:`scale(${k})`},{opacity:1,transform:"none"}],ms);

/* свежие слова ответа проявляются, а не выскакивают */
const bloom={key:"",n:0,b:[]};
function flower(root,key){if(calm()||!root)return;const t=performance.now(),len=root.textContent.length;if(bloom.key!==key){bloom.key=key;bloom.n=0;bloom.b=[]}
  const b=bloom.b;if(len>bloom.n){b.push([bloom.n,t]);bloom.n=len}while(b.length&&t-b[0][1]>420)b.shift();if(!b.length)return;
  const w=document.createTreeWalker(root,4),l=[];let at=0;for(let n;n=w.nextNode();at+=n.data.length)if(at+n.data.length>b[0][0]&&!n.parentNode.closest("math"))l.push([n,at]);
  for(const[n,from]of l){const f=document.createDocumentFragment(),s=n.data;let p=0;
    for(let i=0;i<=b.length;i++){const end=i<b.length?Math.min(s.length,Math.max(0,b[i][0]-from)):s.length;if(end>p){const part=s.slice(p,end);if(i){const e=document.createElement("span");e.className="nw";e.style.animationDelay=Math.round(b[i-1][1]-t)+"ms";e.textContent=part;f.append(e)}else f.append(part);p=end}}
    n.replaceWith(f)}}

/* знак: у «Чата» и «Кода» разное тело и общий кружок */
const BODY={chat:"M86 20A84 84 0 0 1 118.97 26.74A6 6 0 0 1 122.53 31.25A37 37 0 0 0 155.65 61.85A6 6 0 0 1 160.42 65.04A84 84 0 0 1 47.86 178.84L14 189A8 8 0 0 1 4 179L13.25 146A84 84 0 0 1 86 20ZM86 51A53 53 0 1 0 86 157A53 53 0 1 0 86 51Z",
code:"M16 20H80A84 84 0 0 1 120.17 30.23A6 6 0 0 1 123.12 34.03A37 37 0 0 0 149.97 60.88A6 6 0 0 1 153.77 63.83A84 84 0 0 1 80 188H16A16 16 0 0 1 0 172V36A16 16 0 0 1 16 20ZM50.78 71.77L78.78 97.77A8.5 8.5 0 0 1 78.78 110.23L50.78 136.23A8.5 8.5 0 0 1 39.22 123.77L60.51 104L39.22 84.23A8.5 8.5 0 0 1 50.78 71.77ZM88 121.5H115A8.5 8.5 0 0 1 115 138.5H88A8.5 8.5 0 0 1 88 121.5Z"};
const signSVG=k=>`<svg viewBox="0 0 184 190" aria-hidden="true"><path fill="#D97757" fill-rule="evenodd" d="${BODY[k]}"/><circle fill="#D97757" cx="159" cy="25" r="25"/></svg>`;

/* Большой знак на стартовом экране собран из частиц. Пока модели нет, они кружат галактикой;
   пока она качается, знак собран ровно на столько же процентов; готова: собран целиком. Курсор их раздвигает.
   Когда всё улеглось, рисование останавливается и не отнимает видеокарту у модели. */
const Sign=(()=>{const cv=document.getElementById("mk"),g=cv.getContext("2d"),STEP=3.3,SC=.62,W=460,H=300;let P=[],kind="",done=1,spin=.35,shown=false,raf=0,last=0,mx=1e4,my=1e4,vx=0,vy=0,hop=0,dpr=0;
  const rnd=(s=>()=>{s=Math.imul(s^s>>>15,1|s)+0x6D2B79F5|0;return((s^s>>>14)>>>0)/4294967296})(11);
  const inside=(path,rule)=>{const l=[],p=new Path2D(path);for(let y=STEP/2;y<190;y+=STEP)for(let x=STEP/2;x<184;x+=STEP)if(g.isPointInPath(p,x,y,rule))l.push([(x-92)*SC,(y-95)*SC]);return l};
  g.setTransform(1,0,0,1,0,0);const dot=inside("M184 25A25 25 0 1 1 134 25A25 25 0 1 1 184 25Z"),shape={};for(const k in BODY)shape[k]=inside(BODY[k],"evenodd");
  const n=Math.max(...Object.values(shape).map(l=>l.length));
  for(let i=0;i<n+dot.length;i++){const d=i>=n,core=rnd()<.34,r=core?4+rnd()*rnd()*46:20+Math.pow(rnd(),1.15)*150,arm=(rnd()*2|0)*Math.PI;P.push({d,i:d?i-n:i,x:0,y:0,u:0,v:0,r,a:core||rnd()<.2?rnd()*6.283:arm+Math.log(r/18)*1.7+(rnd()+rnd()-1)*.85,q:rnd(),c:rnd()<.18?1:rnd()<.24?2:0,s:.75+rnd()*.5})}
  const goal=(p,t)=>{const l=p.d?dot:shape[kind],b=l[p.d?p.i:Math.floor(p.i*l.length/n)];return b};
  const orbit=(p,t)=>{const a=p.a+t*spin*(60/(p.r+24)),x=Math.cos(a)*p.r,z=Math.sin(a)*p.r*.42;return[x*.95-z*.3,x*-.28+z]};
  const COL=()=>document.documentElement.dataset.theme==="dark"||!document.documentElement.dataset.theme&&matchMedia("(prefers-color-scheme:dark)").matches?["#D97757","#f1c9a5","#c42a47"]:["#D97757","#e39a72","#c42a47"];
  let time=0,colors=COL();
  const frame=t=>{raf=0;if(!shown||document.hidden)return;const dt=Math.min(.033,(t-last)/1000||.016);last=t;time+=dt;const w=cv.clientWidth,r=Math.min(3,devicePixelRatio||1);if(dpr!==r){dpr=r;cv.width=W*r;cv.height=H*r}
    g.setTransform(dpr,0,0,dpr,W*dpr/2,H*dpr/2);g.clearRect(-W/2,-H/2,W,H);let live=done<1||hop>0;const jump=hop>0?Math.sin(Math.PI*Math.min(1,1-hop))*-13:0;hop=Math.max(0,hop-dt*1.7);
    const paths=[new Path2D,new Path2D,new Path2D],side=STEP*SC;
    for(const p of P){const home=p.q<done,b=home?goal(p):orbit(p,time);let tx=b[0],ty=b[1]+(home&&p.d?jump:0);const k=home?70:26,c=home?13:8;let fx=(tx-p.x)*k-p.u*c,fy=(ty-p.y)*k-p.v*c;
      const dx=p.x-mx,dy=p.y-my,q=dx*dx+dy*dy;if(q<4900){const l=Math.sqrt(q)+.01,f=(1-l/70)*(1-l/70)*5200*p.s;fx+=dx/l*f+vx*f*.012;fy+=dy/l*f+vy*f*.012}
      p.u+=fx*dt;p.v+=fy*dt;p.x+=p.u*dt;p.y+=p.v*dt;const off=Math.abs(tx-p.x)+Math.abs(ty-p.y),sp=Math.abs(p.u)+Math.abs(p.v);if(off+sp*.05>.12)live=true;else{p.x=tx;p.y=ty}
      const near=home?Math.max(0,1-off/26):0,z=side*(near*1.04+(1-near)*(.35+p.s*.5));paths[near>.6?0:p.c].rect(p.x-z/2,p.y-z/2,z,z)}
    vx*=.9;vy*=.9;paths.forEach((p,i)=>{g.fillStyle=colors[i];g.fill(p)});if(live)raf=requestAnimationFrame(frame)};
  const wake=()=>{if(shown&&!raf&&!document.hidden){last=performance.now();if(calm()){still();return}raf=requestAnimationFrame(frame)}};
  const still=()=>{dpr=Math.min(3,devicePixelRatio||1);cv.width=W*dpr;cv.height=H*dpr;g.setTransform(dpr*SC,0,0,dpr*SC,(W/2-92*SC)*dpr,(H/2-95*SC)*dpr);g.fillStyle="#D97757";g.fill(new Path2D(BODY[kind]),"evenodd");g.beginPath();g.arc(159,25,25,0,7);g.fill()};
  document.addEventListener("pointermove",e=>{if(!shown)return;const b=cv.getBoundingClientRect(),x=e.clientX-b.left-b.width/2,y=e.clientY-b.top-b.height/2,close=Math.abs(x)<W/2+40&&Math.abs(y)<H/2+40;if(close){if(mx<1e3){vx=x-mx;vy=y-my}mx=x;my=y;wake()}else if(mx<1e3){mx=my=1e4;wake()}},{passive:true});
  document.addEventListener("pointerleave",()=>{mx=my=1e4;wake()});document.addEventListener("visibilitychange",wake);
  setInterval(()=>{if(shown&&done===1&&!document.hidden&&document.hasFocus()&&!calm()){hop=1;wake()}},7000);
  for(const p of P){[p.x,p.y]=orbit(p,0);p.x*=1.25;p.y*=1.25}
  /* лис роется в знаке: частицы под лапами летят назад и возвращаются */
  const dig=(x,y,d)=>{if(!shown||calm())return;for(const p of P)if(Math.hypot(p.x-x,p.y-y)<30&&Math.random()<.75){p.u+=(-d*(.3+Math.random())+(Math.random()-.5)*.6)*420;p.v-=160+Math.random()*420}wake()};
  return{dig,set(o){const k=kind;if(o.kind)kind=o.kind;if("done"in o)done=o.done;if(o.spin)spin=o.spin;if("shown"in o)shown=o.shown;colors=COL();if(k!==kind||"done"in o||o.shown)wake()},peek:()=>({done,shown,moving:!!raf,off:P.reduce((a,p)=>a+(p.q<done?Math.hypot(goal(p)[0]-p.x,goal(p)[1]-p.y):0),0)/P.length})}})();
