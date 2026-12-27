"use strict";
/* Первое знакомство: язык, имя, установка. С каждым шагом мы отлетаем от галактики всё дальше,
   в конце она сжимается в точку на месте логотипа, и открывается чат. Видеокарту после этого освобождаем. */
const Intro=(()=>{let box=null,step="",over=false,gal=null,shown="";
/* пока не спросили сервер, прячем окно под чёрным, чтобы интерфейс не мигнул */
if(!Lang.known()){box=document.createElement("div");box.id="intro";document.body.append(box)}
function galaxy(cv){const g=cv.getContext("webgl",{antialias:false,alpha:false,powerPreference:"high-performance"});if(!g)return null;
  const N=innerWidth<700?34000:82000,D=N*.035|0,TR=12;
  const rnd=(s=>()=>{s|=0;s=s+0x6D2B79F5|0;let t=Math.imul(s^s>>>15,1|s);t=t+Math.imul(t^t>>>7,61|t)^t;return((t^t>>>14)>>>0)/4294967296})(7),gauss=()=>(rnd()+rnd()+rnd()+rnd()-2)/2;
  /* r, угол, высота, размер | оттенок, яркость, фаза, туман ли */
  const a=new Float32Array(N*8);for(let i=0;i<N;i++){const fog=i<D,core=!fog&&rnd()<.24,far=!fog&&!core&&rnd()<.07,disc=!core&&!far&&rnd()<(fog?.2:.27);let r=core?Math.abs(gauss())*.5:.12+Math.pow(rnd(),.72)*1.5;if(far)r=1.2+rnd()*2.2;
    const arm=(rnd()*2|0)*Math.PI+(rnd()<.28?Math.PI/2:0),wide=(fog?.5:.36)/(.55+r*.55);let an=arm+Math.log(r+.09)*2.35+gauss()*wide*(rnd()<.2?2.6:1);if(core||far||disc)an=rnd()*6.2832;
    const z=core?gauss()*.22*(1-Math.min(1,r*1.2)):far?gauss()*1.1:gauss()*(.055+.03*r);a.set([r,an,z,fog?30+rnd()*52:Math.pow(rnd(),9)*5.2+.95,Math.min(1,Math.max(0,r/1.45+gauss()*.3)),fog?.012+rnd()*.016:.25+rnd()*.75,rnd()*6.28,fog?1:0],i*8)}
  const VS=`precision highp float;attribute vec4 A,B;uniform float T,Z;uniform vec2 V,P,O,PX;uniform vec3 C[${TR}];uniform vec2 W[${TR}];varying vec4 K;varying float F;
void main(){float r=A.x,an=A.y+T*.05/(r+.35);vec3 p=vec3(cos(an)*r,A.z,sin(an)*r);p.y+=.02*sin(T*.7+B.z+r*4.);float lit=0.;
for(int i=0;i<${TR};i++){vec2 d=p.xz-C[i].xy;float g=C[i].z*exp(-dot(d,d)*11.);vec2 n=d/(length(d)+.06);p.xz+=n*g*.2+W[i]*g*1.1+vec2(-n.y,n.x)*g*.05;p.y+=g*.17*sin(B.z*3.+T);lit+=g;}
vec3 q=vec3(p.x,p.y*sin(1.02)-p.z*cos(1.02),p.y*cos(1.02)+p.z*sin(1.02));float ro=-.36;q.xy=mat2(cos(ro),-sin(ro),sin(ro),cos(ro))*q.xy;float dep=Z-q.z,near=smoothstep(.04,.5,dep);if(dep<.04){gl_Position=vec4(3.,3.,3.,1.);gl_PointSize=1.;K=vec4(0.);F=0.;return;}vec2 s=(q.xy*2.1+P*(.06+.05*q.z))/dep;gl_Position=vec4(s*V+O,0.,1.);
float tw=.78+.22*sin(T*(1.+B.z*.4)+B.z*9.);gl_PointSize=A.w*(B.w>.5?PX.x*3.:PX.y*(1.+lit*.35))*2.9/dep;
vec3 c=mix(vec3(1.,.93,.82),vec3(.96,.52,.29),smoothstep(.05,.5,B.x));c=mix(c,vec3(.78,.13,.16),smoothstep(.42,.95,B.x));if(fract(B.z*7.)>.9)c=vec3(.86,.9,1.);
K=B.w>.5?vec4(c,B.y/(1.+lit*2.2)):vec4(c+lit*.18,B.y*tw*(1.+lit*.3));F=B.w;K.a*=near;gl_PointSize=min(gl_PointSize,PX.x*170.);}`;
  const FS=`precision mediump float;varying vec4 K;varying float F;void main(){float d=length(gl_PointCoord-.5)*2.;float a=F>.5?pow(max(0.,1.-d),1.7):smoothstep(1.,.15,d);gl_FragColor=vec4(K.rgb*K.a*a,1.);}`;
  let pr;const sh=(t,s)=>{const o=g.createShader(t);g.shaderSource(o,s);g.compileShader(o);if(!g.getShaderParameter(o,g.COMPILE_STATUS))throw new Error(g.getShaderInfoLog(o));return o};
  try{pr=g.createProgram();g.attachShader(pr,sh(g.VERTEX_SHADER,VS));g.attachShader(pr,sh(g.FRAGMENT_SHADER,FS));g.linkProgram(pr);g.useProgram(pr)}catch(e){console.warn(e.message);return null}
  g.bindBuffer(g.ARRAY_BUFFER,g.createBuffer());g.bufferData(g.ARRAY_BUFFER,a,g.STATIC_DRAW);for(const[n,o]of[["A",0],["B",16]]){const l=g.getAttribLocation(pr,n);g.enableVertexAttribArray(l);g.vertexAttribPointer(l,4,g.FLOAT,false,32,o)}
  g.enable(g.BLEND);g.blendFunc(g.ONE,g.ONE);g.clearColor(0,0,0,1);const u={};for(const n of["T","Z","V","P","O","PX","C","W"])u[n]=g.getUniformLocation(pr,n);
  const tr=Array.from({length:TR},()=>[0,0,0,0,0]);let head=0,last=null,mx=0,my=0,sx=0,sy=0,inside=false,vx=1,vy=1,dpr=1,raf=0,t0=performance.now(),pt=0,dead=false;
  /* вид: Z даль, x и y место центра на экране (−1…1) */
  const now={Z:9,x:0,y:.1};let from={...now},to=null,at=0,len=1,done=null;
  const size=()=>{const w=cv.clientWidth||1,h=cv.clientHeight||1;dpr=Math.min(devicePixelRatio||1,1.6);cv.width=w*dpr;cv.height=h*dpr;const as=w/h;vy=Math.min(1.75,1.3*as);vx=vy/as;if(calm())frame(performance.now())};
  const plane=(nx,ny)=>{const X=(nx-now.x)/vx/2.1,Y=(ny-now.y)/vy/2.1,c=Math.cos(-.36),s=Math.sin(-.36),ux=c*X-s*Y,uy=s*X+c*Y,cs=Math.cos(1.02),sn=Math.sin(1.02),z=-uy*now.Z/(cs-uy*sn);return[ux*(now.Z-z*sn),z]};
  const move=e=>{mx=e.clientX/innerWidth*2-1;my=1-e.clientY/innerHeight*2;inside=true},out=()=>{inside=false;last=null};addEventListener("pointermove",move,{passive:true});document.addEventListener("pointerleave",out);
  function frame(ms){const t=(ms-t0)/1000,dt=Math.min(.05,Math.max(0,t-pt));pt=t;
    if(to){const k=Math.min(1,(ms-at)/len),e=k<.5?4*k*k*k:1-Math.pow(-2*k+2,3)/2;now.Z=Math.exp(Math.log(from.Z)+(Math.log(to.Z)-Math.log(from.Z))*e);now.x=from.x+(to.x-from.x)*e;now.y=from.y+(to.y-from.y)*e;if(k===1){to=null;const f=done;done=null;f?.()}}
    if(dead)return;sx+=((inside?mx:0)-sx)*Math.min(1,dt*2.4);sy+=((inside?my:0)-sy)*Math.min(1,dt*2.4);for(const q of tr)q[2]*=Math.exp(-dt*1.5);
    if(inside&&now.Z<6){const c=plane(mx,my);if(Math.abs(c[0])<4&&Math.abs(c[1])<4){const h=tr[head];if(!last){last=c;h.splice(0,5,c[0],c[1],0,0,0)}const dx=c[0]-last[0],dy=c[1]-last[1],l=Math.hypot(dx,dy);
      if(l>.16){head=(head+1)%TR;const k=Math.min(1,.12/l);tr[head]=[c[0],c[1],h[2]*.75,dx*k,dy*k];last=c;h[2]*=.55}else{h[0]=c[0];h[1]=c[1]}const n=tr[head];n[2]+=(1-n[2])*Math.min(1,dt*5)}}
    g.viewport(0,0,cv.width,cv.height);g.clear(g.COLOR_BUFFER_BIT);g.uniform1f(u.T,t+20);g.uniform1f(u.Z,now.Z);const k=vx*cv.clientWidth/1575;g.uniform2f(u.PX,dpr*k,dpr*Math.sqrt(k));g.uniform2f(u.V,vx,vy);g.uniform2f(u.P,-sx,-sy);g.uniform2f(u.O,now.x,now.y);
    g.uniform3fv(u.C,new Float32Array(tr.flatMap(q=>q.slice(0,3))));g.uniform2fv(u.W,new Float32Array(tr.flatMap(q=>q.slice(3))));g.drawArrays(g.POINTS,0,N)}
  const loop=ms=>{if(dead)return;frame(ms);if(!dead)raf=requestAnimationFrame(loop)};const ro=new ResizeObserver(size);ro.observe(cv);size();if(!calm())raf=requestAnimationFrame(loop);
  return{fly(v,ms,f){if(calm()){Object.assign(now,v);frame(performance.now());f?.();return}from={...now};to=v;at=performance.now();len=ms;done=f},
    end(){dead=true;cancelAnimationFrame(raf);ro.disconnect();removeEventListener("pointermove",move);document.removeEventListener("pointerleave",out);g.getExtension("WEBGL_lose_context")?.loseContext()}}}
const VIEW={lang:{Z:1.75,x:0,y:.16},name:{Z:4.7,x:0,y:.42},install:{Z:9.6,x:0,y:.5}};
const PG={lang:()=>`<p class="ch"><span lang="ru">Выбери язык</span><i></i><span lang="en">Choose your language</span></p><div class="ls"><button type="button" class="lg" data-l="ru" lang="ru">Русский</button><button type="button" class="lg" data-l="en" lang="en">English</button></div>`,
  name:()=>`<h1>Как тебя зовут?</h1><p>Так я буду к тебе обращаться. Имя останется на этом компьютере.</p><input id="iname" maxlength="40" autocomplete="off" spellcheck="false" aria-label="Имя" placeholder="Имя"><div class="bt"><button type="button" class="go" data-n>Дальше</button><button type="button" class="no" data-skip>Без имени</button></div>`,
  install:()=>`<h1 id="ih"></h1><p id="ip"></p><div id="ib"></div><div class="bt" id="iz"></div>`};
function open(k,ms){step=k;shown="";const old=box.querySelector(".st"),n=document.createElement("div");n.className="st";n.dataset.k=k;n.innerHTML=PG[k]();if(old){old.style.pointerEvents="none";old.inert=true;const a=old.animate([{opacity:1,transform:"none"},{opacity:0,transform:"scale(.93)"}],{duration:calm()?1:360,easing:"ease-in",fill:"forwards"});a.onfinish=()=>old.remove()}
  box.append(n);if(k==="install")install();n.animate([{opacity:0,transform:"scale(1.05)"},{opacity:1,transform:"none"}],{duration:calm()?1:800,delay:calm()?0:old?620:900,easing:"cubic-bezier(.2,.8,.2,1)",fill:"backwards"});gal?.fly(VIEW[k],ms);
  setTimeout(()=>n.querySelector(k==="lang"?`[data-l=${/^ru|^uk|^be|^kk/.test(navigator.language)?"ru":"en"}]`:k==="name"?"input":".go")?.focus({preventScroll:true}),calm()?0:700)}
function install(){const m=S.model,h=$("ih");if(!h||over)return;const key=m.status+(m.label||"")+(m.error||""),name=S.prefs?.name;
  if(m.status==="ready")return finish();
  if(key!==shown){shown=key;const pause=/остановлено/.test(m.error||""),T=(a,b,c,z)=>{h.textContent=a;$("ip").textContent=b;$("ip").className=z||"";$("ib").innerHTML=c?`<div class="bar"><i></i></div><div class="nums"><span></span><span></span></div>`:""},B=l=>$("iz").innerHTML=l.map(([d,t,c])=>`<button type="button" class="${c||"go"}" data-${d}>${t}</button>`).join("");
    if(m.status==="download"){T("Устанавливаю Lithium","Только в первый раз. Окно можно закрыть, потом продолжу с этого же места.",true);B([["app","Открыть Дофамин","no"],["stop","Пауза","no"]])}
    else if(m.status==="loading"){T("Просыпаюсь…","Ещё немного, и можно начинать.");B([])}
    else if(m.status==="error"){T(pause?"Пауза":"Не получилось",pause?"Скачанное сохранено.":cap(m.error||""),false,pause?"":"er");B([["get",pause?"Продолжить":"Попробовать ещё раз"],["app","Открыть Дофамин","no"]])}
    else{T(name?`Приятно познакомиться, ${name}`:"Приятно познакомиться","Осталось установить Lithium. Она работает прямо на этом компьютере, без лимитов. Нужно около 3 ГБ, один раз.");B([["get","Установить"],["app","Позже","no"]])}}
  if(m.status==="download"){const b=$("ib");b.querySelector("i").style.transform=`scaleX(${m.total?m.have/m.total:0})`;const[x,y]=b.querySelectorAll(".nums span");x.textContent=`${gb(m.have,m.total)} из ${gb(m.total,m.total)}`;y.textContent=left.now||""}}
/* галактика улетает в точку на месте знака, чёрное растворяется */
function finish(){if(over)return;over=true;const pg=box.querySelector(".st"),r=$("mk").getBoundingClientRect(),x=(r.left+r.width/2)/innerWidth*2-1,y=1-(r.top+r.height/2)/innerHeight*2;pg?.animate([{opacity:1},{opacity:0}],{duration:calm()?1:400,fill:"forwards"});box.inert=true;
  const bye=()=>{const a=box.animate([{opacity:1},{opacity:0}],{duration:calm()?1:520,easing:"ease-out",fill:"forwards"});a.onfinish=()=>{gal?.end();box.remove();box=null;$("q").focus()}};if(gal)gal.fly({Z:70,x:r.width?x:0,y:r.width?y:.2},1500,bye);else bye()}
const save=async p=>{await api("prefs",p);Object.assign(S.prefs,p)};
async function click(e){const b=e.target.closest("button");if(!b)return;const d=b.dataset;try{
  if(d.l){Lang.set(d.l);await save({lang:d.l});open("name",1700)}
  if("n"in d||"skip"in d){await save({name:"skip"in d?"":$("iname").value.trim()});ui();if(S.model.status==="ready")finish();else open("install",1900)}
  if("get"in d){b.disabled=true;await api("setup",{local:true})}if("stop"in d)await api("cancel",{});if("app"in d)finish()}catch(x){b.disabled=false;note(x.message,true);let p=box?.querySelector(".er.x");if(box&&!p){p=document.createElement("p");p.className="er x";box.querySelector(".st").append(p)}if(p)p.textContent=x.message}}
return s=>{if(over||!s.prefs)return;if(s.prefs.lang&&!step){over=true;box?.remove();box=null;return}
  if(!step){if(!box){box=document.createElement("div");box.id="intro";document.body.append(box)}box.setAttribute("role","dialog");box.setAttribute("aria-modal","true");box.setAttribute("aria-label","Дофамин");box.innerHTML='<canvas aria-hidden="true"></canvas>';box.onclick=click;box.onkeydown=e=>{e.stopPropagation();if(e.key==="Enter"&&e.target.id==="iname"&&!e.isComposing){e.preventDefault();box.querySelector("[data-n]").click()}
      if(e.key==="Tab"){const l=[...box.querySelectorAll(".st:not([inert]) button,.st:not([inert]) input")],i=l.indexOf(document.activeElement);if(l.length){e.preventDefault();l[(i+(e.shiftKey?-1:1)+l.length)%l.length].focus()}}};gal=galaxy(box.firstChild);open("lang",2600)}
  else if(step==="install")install()}})();
