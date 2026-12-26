"use strict";
/* Снег и лиса. В «Чате» снег обычный и снеговика лепишь ты, в «Коде» всё пиксельное и лепит лиса; она сидит на поле ввода всегда.
   Сугроб лежит на поле ввода. Шары катаешь, берёшь, ставишь друг на друга и кидаешь сам; три шара это снеговик, четвёртый лишний.
   Метким броском снеговика можно сбить, а самого взять и выкинуть. Всё тяжёлое падает, катится и бьётся по-настоящему.
   Холст не ловит мышь: щелчки забираем только там, где лежит снег, стоит снеговик или сидит лиса. */
const Snow=(()=>{const cv=document.getElementById("snow"),g=cv.getContext("2d"),main=document.querySelector("main"),view=()=>({left:0,top:0,width:innerWidth,height:innerHeight}),box=main.querySelector(".box"),btn=document.getElementById("snowb"),U=3,V=2,CELL=4,SIZE=[17,13,9.5,8];
  let on=false,W=0,H=0,dpr=1,raf=0,timer=0,last=0,tick=0,now=0,quick=0,F=[],pile=[],puff=[],junk=[],yard={chat:[],code:[]},ball=null,held=null,grab=null,at0=null,fox=null,mind=null,later=0,step=0,fade=0,L=0,R=0,G=0,col=null,laid=false,seen="";
  const rnd=(a,b)=>a+Math.random()*(b-a),clamp=(x,a,b)=>Math.max(a,Math.min(b,x)),px=()=>sec==="code",men=()=>yard[px()?"code":"chat"],man=()=>men()[0];
  const color=()=>{const t=document.documentElement.dataset.theme,d=t==="dark"||!t&&matchMedia("(prefers-color-scheme:dark)").matches;
    col=d?{dark:true,fl:"#ffffff",hi:"#ffffff",sn:"#e9eff7",sh:"#bccadd",ed:"#aabacf",coal:"#23262b",hat:"#4b515c",stick:"#a47a55"}:{dark:false,fl:"#9db6d6",hi:"#ffffff",sn:"#eaf1fa",sh:"#c3d3e8",ed:"#9fb5d1",coal:"#2c2f36",hat:"#2c2f36",stick:"#7d5636"}};
  const save=()=>{for(const k in yard)mem("men_"+k,JSON.stringify(yard[k].map(m=>({x:+m.x.toFixed(4),b:m.b,h:m.hat?1:0}))))};
  try{for(const k in yard)yard[k]=JSON.parse(mem("men_"+k)||"[]").filter(m=>m.x>=0&&m.x<=1&&Array.isArray(m.b)&&m.b.length>0&&m.b.length<4&&m.b.every(r=>r>0&&r<30)).slice(0,1).map(m=>({x:m.x,b:m.b,hat:m.b.length===3&&(k==="chat"||!!m.h),hop:0,pop:1}))}catch{}

  /* земля: верхний край поля ввода со скруглёнными углами */
  const measure=()=>{const m=view(),b=box.getBoundingClientRect(),d=Math.min(2,devicePixelRatio||1);if(m.width!==W||m.height!==H||d!==dpr){W=m.width;H=m.height;dpr=d;cv.width=Math.round(W*d);cv.height=Math.round(H*d);seen=""}
    L=b.width?b.left-m.left:0;R=b.width?b.right-m.left:0;G=b.top-m.top;if(R>L){if(at0&&(at0[0]!==L||at0[1]!==R||at0[2]!==G))for(const j of junk){j.x+=j.x>(at0[0]+at0[1])/2?R-at0[1]:L-at0[0];j.y+=G-at0[2];j.sleep=false}at0=[L,R,G]}const n=Math.ceil((R-L)/CELL);if(n!==pile.length){const o=pile;pile=Array.from({length:n},(_,i)=>o.length?o[Math.floor(i*o.length/n)]:0)}
    document.body.classList.toggle("men",R>L&&(px()||on&&men().length>0))};
  const edge=x=>{const d=Math.min(x-L,R-x),q=20;return d>=q?0:d<=0?q:q-Math.sqrt(q*q-(q-d)*(q-d))};
  const most=i=>{const d=Math.min(i,pile.length-1-i)*CELL;return clamp((d-3)/26,0,1)*(10+Math.sin(i*.13)*1.8+Math.sin(i*.041+1)*2.2)};
  const deep=x=>on||fade>0?pile[clamp(Math.floor((x-L)/CELL),0,pile.length-1)]||0:0;
  const heap=(x,v)=>{const c=Math.floor((x-L)/CELL);for(let i=c-7;i<=c+7;i++)if(i>=0&&i<pile.length)pile[i]=Math.min(most(i),pile[i]+v*(1-Math.abs(i-c)/8))};
  const scoop=(x,r)=>{const c=Math.floor((x-L)/CELL),k=Math.ceil(r/CELL/2);for(let i=c-k;i<=c+k;i++)if(pile[i]>0)pile[i]=Math.max(.8,pile[i]*.82)};
  const ground=x=>G+1+edge(x)-deep(x)*.7,at=m=>L+m.x*(R-L);
  const burst=(x,y,n,s=1)=>{if(calm())return;for(let i=0;i<n;i++){const a=rnd(0,6.28),v=rnd(20,95)*s;puff.push({x,y,u:Math.cos(a)*v,v:Math.sin(a)*v-45*s,l:1,r:rnd(1,2.6)})}};
  /* где в снеговике какой шар: [x, y, радиус] снизу вверх */
  const stack=(m,y,k=1)=>{const x=at(m),c=[];m.b.forEach((r,i)=>{if(i===3&&m.hat)y-=m.b[2]*.95;y-=i?r*.72:r*.93;c.push([x,y,i===m.b.length-1?r*k:r]);y-=r*.9});return c};
  const tall=m=>{const c=stack(m,0).at(-1);return-c[1]+c[2]};

  const flake=y=>{const z=Math.random();return{x:rnd(-20,W+20),y:y??rnd(-60,-6),z,r:.7+z*z*1.6,v:15+z*24,a:rnd(0,6.28),w:rnd(.5,1.2)}};
  const fall=dt=>{const want=calm()||!on?0:clamp(Math.round(W*H/(px()?6500:9000)),24,px()?210:150);while(F.length<want)F.push(flake(laid?rnd(-H,-6):rnd(-H*.5,H*.7)));laid=true;
    for(let i=F.length;i--;){const f=F[i];f.a+=dt*f.w;f.y+=f.v*dt;f.x+=Math.sin(f.a)*9*dt+3*dt;const land=R>L&&f.x>L&&f.x<R&&f.y>ground(f.x)&&f.y<ground(f.x)+14;if(land)heap(f.x,.55);if(land||f.y>H+6){if(F.length>want||!on)F.splice(i,1);else F[i]=flake()}}
    if(on)for(let i=0;i<pile.length;i++)pile[i]=calm()?most(i):Math.min(most(i),pile[i]+dt*(pile[i]<most(i)*.6?.9:.12));
    for(let i=puff.length;i--;){const p=puff[i];p.v+=190*dt;p.x+=p.u*dt;p.y+=p.v*dt;p.l-=dt*1.6;if(p.l<=0)puff.splice(i,1)}
    for(const m of men()){m.hop=Math.max(0,m.hop-dt*1.8);m.pop=Math.min(1,m.pop+dt*3.4)}};

  /* Физика развала: круглые тела, тяжесть, трение, вращение. Считается мелкими равными шагами, чтобы не зависеть от скорости экрана. */
  const hit=(a,b,nx,ny,pen,ra,rb)=>{const ia=1/a.m,ib=b?1/b.m:0,vx=(b?b.u:0)-a.u,vy=(b?b.v:0)-a.v,vn=vx*nx+vy*ny,push=Math.max(0,pen-.25)*.35/(ia+ib);a.x-=nx*push*ia;a.y-=ny*push*ia;if(b){b.x+=nx*push*ib;b.y+=ny*push*ib}
    if(vn>=0)return;const j=-(1+(vn<-90?.16:0))*vn/(ia+ib),tx=-ny,ty=nx,vt=vx*tx+vy*ty-(b?b.w*rb:0)-a.w*ra,f=clamp(-vt/(3*(ia+ib)),-.6*j,.6*j);
    a.u-=(nx*j+tx*f)*ia;a.v-=(ny*j+ty*f)*ia;a.w-=f*2*ia/ra;if(b){b.u+=(nx*j+tx*f)*ib;b.v+=(ny*j+ty*f)*ib;b.w-=f*2*ib/rb}
    if(vn<-150&&a.t-(a.p??-1)>.12){a.p=a.t;burst(a.x+nx*ra,a.y+ny*ra,Math.min(9,-vn/40),.55)}};
  const lie=(b,h,flat)=>{b.touch=true;b.w*=1-Math.min(1,(flat?9:1.5)*h);b.u*=1-Math.min(1,(flat?7:.5)*h);if(flat){const q=Math.round(b.a/Math.PI)*Math.PI;b.a+=(q-b.a)*Math.min(1,12*h)}};
  /* снеговик пока стоит, он как стена: слабый толчок выдержит, сильный удар его валит, снежок сбивает шляпу */
  const wall=b=>{const m=man();if(!m||held||b===grab||!b.c)return;const c=stack(m,ground(at(m))+2);for(let i=0;i<c.length;i++){const[x,y,r]=c[i],cr=r*.81,dx=x-b.x,dy=y-b.y,d=Math.hypot(dx,dy)||.01,pen=b.c+cr-d;if(pen<=0)continue;const nx=dx/d,ny=dy/d,v=b.u*nx+b.v*ny,hard=230*clamp(11/b.r,.7,2.2);
      if(v>210&&i===2&&m.hat&&b.k==="ball"&&v<hard*1.6){m.hat=false;junk.push(thing("hat",x,y-r*1.2,r,{u:b.u*.7,v:-190,w:Math.sign(b.u||1)*5,keep:!px()}));save()}
      if(b.k==="ball"&&v>hard){if(b.r<7.5){burst(b.x,b.y,14,1.1);b.gone=true;m.hop=.3;return}crash(m);b.u*=.92;return}
      if(b.r<7.5&&v>330){burst(b.x,b.y,12,1);b.gone=true;m.hop=.25;return}hit(b,null,nx,ny,pen,b.c,0)}};
  const thing=(k,x,y,r,o)=>{const b={k,x,y,r,c:k==="ball"?r*.81:k==="hat"?4:0,g:k==="ball"?r*.93:k==="hat"?r*.62:2,m:k==="ball"?r*r:k==="hat"?26:9,u:0,v:0,w:0,a:0,l:1,t:0,...o};return b};
  const size=(b,r)=>{b.r=r;b.c=r*.81;b.g=r*.93;b.m=r*r};
  const ticks=h=>{for(const b of junk){if(b.sleep&&b!==grab)continue;b.t+=h;b.touch=false;if(b===grab){b.u=clamp((grab.tx-b.x)*26,-1500,1500);b.v=clamp((grab.ty-b.y)*26,-1500,1500);b.m=b.r*b.r*30}else{b.v+=(b.k==="scarf"?430:900)*h;if(b.k==="scarf"){b.v*=1-2.5*h;b.u+=Math.sin(b.t*9)*160*h}}b.x+=b.u*h;b.y+=b.v*h;b.a+=b.w*h}
    const Y=G-1,q=20;for(let n=0;n<4;n++){
      for(let i=0;i<junk.length;i++)for(let j=i+1;j<junk.length;j++){const a=junk[i],b=junk[j];if(!a.c||!b.c||a.sleep&&b.sleep)continue;const dx=b.x-a.x,dy=b.y-a.y,d=Math.hypot(dx,dy)||.01,pen=a.c+b.c-d;if(pen>0){if(pen>.5||Math.hypot(a.u-b.u,a.v-b.v)>12)a.sleep=b.sleep=false;hit(a,b,dx/d,dy/d,pen,a.c,b.c)}}
      for(const b of junk){if(b.sleep)continue;if(!b.gone)wall(b);const r=b.g*b.l;if(!(R>L))continue;if(b.x>=L+q&&b.x<=R-q){const pen=b.y+r-Y;if(pen>0&&b.y<Y+8){hit(b,null,0,1,pen,r,0);if(!n&&b!==grab)lie(b,h,b.k!=="ball");b.touch=true}}
        else{const cx=b.x<L+q?L+q:R-q,dx=cx-b.x,dy=Y+q-b.y,d=Math.hypot(dx,dy)||.01,pen=r+q-d;if(pen>0&&b.y<Y+q+r)hit(b,null,dx/d,dy/d,pen,r,0)}}}
    for(let i=junk.length;i--;){const b=junk[i];if(b===grab){b.m=b.r*b.r;continue}b.still=b.touch&&Math.abs(b.u)+Math.abs(b.v)<16?(b.still||0)+h:0;if(b.keep){b.sleep=b.sleep||b.still>.5;if(b.sleep)b.u=b.v=b.w=0}else if(b.still>1.1||b.t>7)b.melt=true;if(b.melt){b.l-=h*.75;if(b.l>.25&&b.x>L&&b.x<R&&b.k==="ball")heap(b.x,h*3)}if(b.gone||b.l<=.05||b.y>H+60||b.x<-90||b.x>W+90)junk.splice(i,1)}};
  /* шар поставили сверху или он сам мягко лёг на верхушку: становится частью снеговика */
  const settle=(b,tol)=>{const m=man();if(held||b.gone||b.melt)return false;if(m){const y0=ground(at(m))+2,[x,y,r]=stack(m,y0).at(-1);
      if(b.k==="hat"){if(m.b.length!==3||m.hat||Math.abs(b.x-x)>tol+4||b.y<y-r-34||b.y>y)return false;m.hat=true;m.hop=.4}
      else{const top=y-r*.9-(m.hat?m.b[2]*.95:0)-b.r*.72;if(m.b.length>3||Math.abs(b.x-x)>tol||b.y<top-tol*1.7||b.y>top+r*.8)return false;put(m,b.r)}}
    else{if(b.k!=="ball")return false;const a=junk.find(a=>a!==b&&a.k==="ball"&&a.keep&&a.r>=8&&a.x>L+20&&a.x<R-20&&Math.abs(a.y+a.g-G+1)<5&&Math.abs(b.x-a.x)<tol&&b.y<a.y-a.r*.8&&b.y>a.y-a.r-b.r-tol*1.7);if(!a)return false;junk.splice(junk.indexOf(a),1);const m={x:(a.x-L)/(R-L),b:[+a.r.toFixed(1)],hop:0,pop:1};men().push(m);put(m,b.r)}
    const i=junk.indexOf(b);if(i>=0)junk.splice(i,1);later=now+8;save();return true};
  const put=(m,r)=>{const n=m.b.length+1,y=ground(at(m))-tall(m);m.b.push(+Math.min(r,m.b.at(-1)*.88).toFixed(1));if(n===4)return crash(m,null,{blow:170});m.pop=.4;burst(at(m),y,n===3?14:6,.7);if(n===3){m.hop=.7;if(!px())m.hat=true}save()};
  const messy=()=>junk.some(b=>!b.keep);
  const crash=(m,y0,{blow=0,u=0,v=0}={})=>{const l=men(),i=l.indexOf(m);if(i<0)return;const c=stack(m,y0??ground(at(m))+2),side=Math.random()<.5?-1:1;later=now+2.5;
    if(calm())heap(at(m),5);else{const add=(k,x,y,r,o)=>junk.push(thing(k,x,y,r,o));
      c.forEach(([x,y,r],i)=>add("ball",x+side*i*rnd(.7,1.5),y,r,{part:i===2?"head":i===1&&c.length>2?"mid":"",u:u+side*i*rnd(2,7),v:v+(i===3?blow:0),w:u/r*.3}));
      if(c.length>2){const[,a,f]=c;add("stick",a[0]-a[2]*1.3,a[1]-4,8,{a:.75,u:u*.8-rnd(20,50),v:v-40,w:-3});add("stick",a[0]+a[2]*1.3,a[1]-4,8,{a:-.5,u:u*.8+rnd(20,50),v:v-40,w:3});add("scarf",f[0],f[1]+f[2]*.95,9,{u:u*.7+side*18,v:v-30});
        if(m.hat)add("hat",f[0]+side*2,f[1]-f[2]*1.2,f[2],{a:.1,u:u+side*rnd(5,14),v,w:side*rnd(.5,1.5)})}}
    l.splice(i,1);save();if(fox)mind=scare(at(m))};

  /* обычная кисть; a: поворот */
  const orb=(x,y,r,turn)=>{const q=g.createRadialGradient(x-r*.35,y-r*.45,r*.1,x,y,r*1.05),A=g.globalAlpha;q.addColorStop(0,col.hi);q.addColorStop(.6,col.sn);q.addColorStop(1,col.sh);g.fillStyle=q;g.beginPath();g.arc(x,y,r,0,7);g.fill();g.strokeStyle=col.ed;g.globalAlpha=A*.55;g.lineWidth=.8;g.stroke();if(turn!=null){g.fillStyle=col.ed;for(let i=0;i<4;i++){g.beginPath();g.arc(x+Math.cos(turn+i*1.7)*r*.55,y+Math.sin(turn+i*1.7)*r*.55,r*.09,0,7);g.fill()}}g.globalAlpha=A};
  const line=(w,c,...p)=>{g.strokeStyle=c;g.lineWidth=w;g.lineCap=g.lineJoin="round";g.beginPath();p.forEach((q,i)=>i?g.lineTo(q[0],q[1]):g.moveTo(q[0],q[1]));g.stroke()};
  const spot=(x,y,r,c)=>{g.fillStyle=c;g.beginPath();g.arc(x,y,r,0,7);g.fill()};
  const turned=(x,y,a,f)=>{g.save();g.translate(x,y);g.rotate(a);f();g.restore()};
  const soft={
    ball:(x,y,r,a)=>orb(x,y,r,a),
    mid:(x,y,r,a=0)=>{orb(x,y,r);turned(x,y,a,()=>{spot(0,r*.1,1.4,col.coal);spot(0,r*.55,1.4,col.coal)})},
    head:(x,y,r,a=0)=>{orb(x,y,r);turned(x,y,a,()=>{spot(-r*.36,-r*.2,r*.13,col.coal);spot(r*.36,-r*.2,r*.13,col.coal);for(let i=-2;i<=2;i++)spot(i*r*.2,r*(.52-Math.abs(i)*.07),r*.065,col.coal);g.fillStyle="#ee8a2f";g.beginPath();g.moveTo(-1,-r*.02);g.lineTo(r*1.05,r*.2);g.lineTo(-1,r*.28);g.fill()})},
    hat:(x,y,r,a)=>turned(x,y,a,()=>{g.fillStyle=col.dark?"#15171b":col.coal;g.strokeStyle=col.dark?"#7c8592":"#0000";g.lineWidth=.8;g.beginPath();g.roundRect(-r*.62,-r*.62,r*1.24,r*1.15,2);g.fill();g.stroke();g.beginPath();g.roundRect(-r*1.05,r*.4,r*2.1,r*.24,2);g.fill();g.stroke();g.fillStyle="#D97757";g.fillRect(-r*.6,r*.14,r*1.2,r*.26)}),
    stick:(x,y,r,a)=>turned(x,y,a,()=>{line(2,col.stick,[-r,0],[r,0]);line(1.5,col.stick,[r*.4,0],[r*.9,-4])}),
    scarf:(x,y,r,a)=>turned(x,y,a,()=>{g.fillStyle="#D97757";g.beginPath();g.ellipse(0,0,r,r*.32,0,0,7);g.fill();g.beginPath();g.roundRect(r*.25,0,r*.46,r*1.15,2);g.fill()}),
    man(m,y,k){const c=stack(m,y,k),full=c.length>2;if(full){const[x,h,r]=c[1];line(2,col.stick,[x-r*.8,h-2],[x-r*1.9,h-r*.95]);line(1.5,col.stick,[x-r*1.55,h-r*.62],[x-r*1.95,h-r*.4]);line(2,col.stick,[x+r*.8,h-2],[x+r*1.9,h-r*.6]);line(1.5,col.stick,[x+r*1.55,h-r*.42],[x+r*1.7,h-r*1.05])}
      c.forEach((q,i)=>i===1&&full?this.mid(...q):i===2?0:orb(...q));if(full){const[x,h,r]=c[2];this.head(x,h,r);this.scarf(x,h+r*.95,r*.95,0);if(m.hat)this.hat(x+r*.05,h-r*1.2,r,.1)}}};

  /* пиксельная кисть: сетка 3×3, повороты тоже по сетке */
  const s=v=>Math.round(v/U)*U,cell=(x,y,c)=>{g.fillStyle=c;g.fillRect(x,y,U,U)};
  const disc=(x,y,r,marks,a=0)=>{x=s(x);y=s(y);const n=Math.max(1,Math.round(r/U));for(let j=-n;j<=n;j++)for(let i=-n;i<=n;i++){const d=Math.hypot(i,j);if(d<=n+.3)cell(x+i*U,y+j*U,d>n-.7?col.ed:i+j>n*.55?col.sh:i+j<-n*.8?col.hi:col.sn)}const c=Math.cos(a),q=Math.sin(a);if(marks)for(const[i,j,k]of marks)cell(x+Math.round(i*c-j*q)*U,y+Math.round(i*q+j*c)*U,k)};
  const rot=(x,y,a,n,f)=>{x=s(x);y=s(y);const c=Math.cos(a),q=Math.sin(a);for(let j=-n;j<=n;j++)for(let i=-n;i<=n;i++){const k=f(Math.round(i*c+j*q),Math.round(j*c-i*q));if(k)cell(x+i*U,y+j*U,k)}};
  const pix={
    ball:(x,y,r,a)=>disc(x,y,r,a==null?null:[0,2.1,4.2].map(t=>[Math.cos(t)*r*.5/U,Math.sin(t)*r*.5/U,col.ed]),a||0),
    mid:(x,y,r,a=0)=>disc(x,y,r,[[0,1,col.coal],[0,3,col.coal]],a),
    head:(x,y,r,a=0)=>disc(x,y,r,[[-1,-1,col.coal],[1,-1,col.coal],[0,0,"#ee8a2f"],[1,0,"#ee8a2f"],[2,0,"#ee8a2f"],[-1,2,col.coal],[0,2,col.coal]],a),
    hat:(x,y,r,a)=>rot(x,y,Math.abs(a)<.2?0:a,6,(i,j)=>{i=Math.abs(i);return j===2?i<5&&col.hat:j===1?i<3&&"#D97757":j<1&&j>-3&&i<3&&col.hat}),
    stick:(x,y,r,a)=>rot(x,y,a,4,(i,j)=>(j===0&&Math.abs(i)<3||i===1&&j===-1)&&col.stick),
    scarf:(x,y,r,a)=>rot(x,y,a,4,(i,j)=>(j===0&&Math.abs(i)<4||i===1&&j>0&&j<4)&&"#D97757"),
    man(m,y,k){const c=stack(m,y,k),full=c.length>2;if(full){const x=s(c[1][0]),h=s(c[1][1]),n=Math.round(c[1][2]/U);for(const d of[-1,1]){for(let i=0;i<4;i++)cell(x+d*(n+i)*U,h-(i>>(d>0?1:0))*U,col.stick);cell(x+d*(n+2)*U,h-(d>0?2:3)*U,col.stick)}}
      c.forEach((q,i)=>i===1&&full?this.mid(...q):i===2?0:disc(...q));if(full){const[x,h,r]=c[2],n=Math.round(r/U);this.head(x,h,r);this.scarf(x,s(h)+n*U,0,0);if(m.hat)this.hat(x,s(h)-(n+2)*U,0,0)}}};

  /* лиса */
  const SIT=["...............K.......K...", "..............KKK.....KKK..", "..............KPOK...KOPK..", "..............OPPOOOOOPPO..", "..............OOOOOOOOOOO..", ".............OOOOOOOOOOOOO.", ".............OOOOOOOOOOOOO.", ".............OOKKOOOOOKKOO.", ".............WOKKOOOOOKKOW.", ".............WWWOOOOOOOWWW.", "..............WWWWOKOWWWW..", "...............WWWKKKWWW...", "....WW...........WWWWW.....", "...WWWW.......OOOWWWWWOO...", "..WWWWWO.....OOOOWWWWWOO...", "..WWWOOO....OOOOOWWWWWOO...", "..OOOOOOO..OOOOOOOWWWOOO...", "..OOOOOOO..OOOOOOOWWWOOO...", "..DOOOOOOOOOOOOOOOOWOOOO...", "..DOOOOOOOOOODDOOOOOOOOO...", "...DOOOOOOOODOOOOOOOOOOO...", "....DDOOOOOODOOOOOOKKOKK...", "......DDDDDDDOOOOOOKKOKK...", "............DKKKKK.KK.KK..."],
    RUN=["......................K...K....", ".....................KOK.KOK...", ".....................KPOKOPK...", ".....................OOOOOOO...", "....................OOOOOOOOO..", ".WWW................OOOOKOOOO..", "WWWWOO.............OOOOOKOOOOOK", "WWWOOOOO.......OOOOOOOOOOOOWWWW", ".WWOOOOOOOOOOOOOOOOOOOOWWWWWWW.", "..DOOOOOOOOOOOOOOOOOOOWWWWWW...", "...DDOOOOOOOOOOOOOOOOOWWWW.....", "......DDOOOOOOOOOOOOOOWWW......", ".........OOOOOOOOOOOOOWW.......", ".........OOOOODDDDOOOOO........"],
    LEGS=[["........OOOO.......OOOO........", "......OOO............OOO.......", ".....KKK...............KKK....."], [".........OOOO....OOOO..........", "..........OOO...OOO............", "...........KKK.KKK............."], [".........OOOO.....OOOO.........", ".........OO.OO...OO..OO........", ".........KK..KK..KK...KK......."]],
    DIG=["..WW......................", ".WWWW.....................", ".WWWOO....................", "..OOOOO...................", "..DOOOOO..................", "...OOOOOO.................", "....OOOOOOOOO.............", "....OOOOOOOOOOOO..........", ".....OOOOOOOOOOOOO........", ".....OOOOOOOOOOOOOOK..K...", ".....OOOOOOOOOOOOOOOKOPK..", ".....OOOO.DOOOOOOOOOOOOO..", ".....OOO....OOOOOOOOKOOOK.", ".....KKK....OOOO.WWWWWWW.."],
    PAW=[["............OO....OO......", "............KK....KK......"], ["..............OO.OO.......", "..............KK.KK......."]],
    FUR={O:"#e8803a",D:"#bd5a22",W:"#fff3e2",K:"#3a231b",P:"#7d3a22"};
  const look=()=>{const o=fox,run=o.pose==="run",air=o.up>1,rows=o.pose==="dig"?[...DIG,...PAW[Math.floor(o.t*15)%2]]:run||air?[...RUN,...LEGS[air?0:[0,2,1,2][Math.floor(o.t*13)%4]]]:SIT,still=rows===SIT,blink=still&&o.t%4.2>4.05,wag=still&&o.t%5<1.5&&Math.floor(o.t*5)%2?1:0,w=rows[0].length,half=w>>1,v=n=>Math.round(n/V)*V,
      x=v(o.x),y=v((o.at??(o.x>L&&o.x<R?ground(o.x)+1:G+6))-o.up)-rows.length*V+(o.pose==="dig"?6+Math.floor(o.t*8)%2*2:0);return{key:[x,y,o.d,still,blink,wag,o.hat,rows.length].join(),draw(){rows.forEach((l,j)=>{for(let i=0;i<w;i++){let c=l[i];if(c===".")continue;if(blink&&c==="K"&&j===7)c="O";const q=wag&&i<8&&j<17&&j>11?1:0;g.fillStyle=c==="W"&&!col.dark?"#f6dfc4":FUR[c];g.fillRect(x+(o.d>0?i-half+q:half-i-q)*V-(o.d>0?0:V),y+j*V,V,V)}});if(o.hat)pix.hat(x+o.d*(still?6:8)*V,y+V*3-U*2,0,0)}}};
  const rest=()=>{const m=on&&man();if(!m)return{x:Math.max(L+40,R-62),d:-1};const r=m.b[0]+29,e=at(m)+r+26<R;return{x:clamp(at(m)+(e?r:-r),L+34,R-34),d:e?-1:1}};
  function*wait(t){while((t-=step)>0)yield}
  function*run(to,v=330){for(;;){const x=typeof to==="function"?to():to,d=x-fox.x;if(Math.abs(d)<=3){fox.x=x;break}fox.pose="run";fox.d=Math.sign(d);fox.x+=fox.d*Math.min(v*step,Math.abs(d));yield}fox.pose="sit"}
  function*leap(x,h,t,mid,each){const x0=fox.x;let k=0,did=false;while(k<1){k=Math.min(1,k+step/t);fox.x=x0+(x-x0)*k;fox.up=Math.sin(Math.PI*k)*h;each?.(k);if(k>=.5&&!did){did=true;mid?.()}yield}fox.up=0}
  /* прыжок на другую высоту: на знак и обратно; y1 пусто значит на снег */
  function*hopTo(x1,y1,h,t){const x0=fox.x,g=()=>ground(fox.x)+1,y0=fox.at??g();let k=0;fox.pose="run";fox.d=Math.sign(x1-x0)||fox.d;while(k<1){k=Math.min(1,k+step/t);fox.x=x0+(x1-x0)*k;fox.at=y0+((y1?y1()??g():g())-y0)*k;fox.up=Math.sin(Math.PI*k)*h;yield}fox.up=0;fox.pose="sit";fox.at=y1?y1():null}
  /* верх большого знака на стартовом экране */
  const perch=()=>{const e=document.getElementById("mk");if(!document.body.classList.contains("home")||!e)return null;const r=e.getBoundingClientRect();return r.width&&r.top+r.height/2>70?{x:r.left+r.width/2-16,y:r.top+r.height/2-45}:null};
  /* роется лапами: в знаке разлетаются его частицы, в сугробе снег */
  function*digIn(t,logo){fox.pose="dig";const T=t;let n=0;while((t-=step)>0){const q=logo?perch():null;if(logo&&!q)break;if(q){fox.x=q.x;fox.at=q.y+Math.min(20,(T-t)*17)}if((n-=step)<=0){n=.09;const x=fox.x+fox.d*18;if(q)Sign.dig(x-q.x-16,-40,fox.d);else{scoop(x,16);burst(x,ground(x)-3,5,1.1)}}yield}fox.pose="sit"}
  /* скатать следующий шар и поставить на место */
  function*make(){const n=man()?.b.length||0,big=SIZE[n],spotX=()=>man()?at(man()):L+(R-L)*(R-L<460?.6:.8),from=Math.max(L+62,spotX()-150-n*12);yield*run(from-30);yield*wait(.12);if(!on||ball||held||grab)return;
    const b=ball={x:from,r:4.5,a:0,fox:true},x0=from,end=()=>spotX()-(n?man()?man().b[0]+big+1:0:0);
    while(b.x<end()){if(ball!==b||!on||n&&!man()){if(ball===b)ball=null;return}while(held)yield;fox.pose="run";fox.d=1;const d=Math.min(118*step,end()-b.x+.01);b.x+=d;b.a+=d/b.r;b.r=Math.max(b.r,4.5+(big-4.5)*Math.min(1,(b.x-x0)/(end()-x0)*1.06));scoop(b.x,b.r);fox.x=b.x-b.r-27;for(const j of junk)if(j.keep&&j.k==="ball"&&j!==grab&&Math.abs(j.x-b.x)<j.r+b.r&&j.y>G-j.r*2){j.sleep=false;j.u=150}yield}
    fox.pose="sit";b.r=big;if(!n){men().push({x:(b.x-L)/(R-L),b:[big],hop:0,pop:1});ball=null;save();yield*wait(.25);return}
    const m=man(),nose=()=>[fox.x+fox.d*(24+b.r*.5),ground(fox.x)-fox.up-20],aim=()=>{const c=stack(m,ground(at(m))+2).at(-1);return[at(m),c[1]-c[2]*.9-b.r*.72]};let y0=null;
    yield*leap(at(m)-m.b[0]-24,tall(m)*.8+8,.62,()=>{if(ball!==b)return;ball=null;if(men().includes(m)&&m.b.length<3)put(m,b.r)},k=>{if(ball!==b)return;const q=Math.min(1,k*2),e=q*q*(3-2*q),A=nose(),B=aim();if(y0===null)y0=ground(b.x)-b.r*.9;b.x+=(A[0]+(B[0]-A[0])*e-b.x)*Math.min(1,q*2.4);b.y=y0+(A[1]+(B[1]-A[1])*e-y0)*Math.min(1,q*2.4)});if(ball===b)ball=null;yield*wait(.2)}
  /* сбегать за шляпой и надеть */
  function*dress(){let q=perch();const has=()=>man()?.b.length===3;
    if(q){const x=clamp(q.x+(at(man())>q.x?70:-70),L+40,R-40);yield*run(x);if(!has())return;yield*hopTo(q.x,()=>perch()?.y,46,.62);if(fox.at==null)return;yield*wait(.18);yield*digIn(1.5,true);if(perch()&&has()){fox.hat=true;yield*leap(fox.x,16,.3);yield*wait(.25)}
      const e=perch()?at(man()||{x:.8})>fox.x?1:-1:1;yield*hopTo(clamp(fox.x+e*78,L+40,R-40),null,30,.5)}
    else{const e=at(man())>(L+R)/2?-1:1;yield*run(()=>man()?clamp(at(man())+e*130,L+40,R-40):fox.x);if(!has())return;fox.d=e;yield*digIn(1.3,false);if(has()){fox.hat=true;yield*leap(fox.x,16,.3)}}
    if(!fox.hat)return;yield*run(()=>man()?rest().x:fox.x);const k=man();if(!k||k.b.length!==3){fox.hat=false;return}fox.d=rest().d;yield*leap(fox.x,tall(k)*.55,.5,()=>{const m=man();fox.hat=false;if(m?.b.length===3){m.hat=true;m.hop=.6;burst(at(m),ground(at(m))-tall(m),14);save()}});fox.hat=false}
  function*scare(x){fox.hat=false;fox.pose="sit";if(fox.at!=null)yield*hopTo(clamp(fox.x+(fox.x>x?90:-90),L+40,R-40),null,30,.45);if(ball?.fox)ball=null;const e=fox.x>=x?1:-1;fox.d=e;yield*leap(clamp(fox.x+e*46,L+34,R-34),34,.34);let to=clamp(fox.x+e*120,L+34,R-34);if(Math.abs(to-x)<90)to=clamp(x-e*190,L+34,R-34);yield*run(to,430);fox.d=x>fox.x?1:-1;while(messy())yield;yield*wait(.6);yield*live()}
  function*live(){for(;;){fox.pose="sit";fox.up=0;fox.at=null;const m=on?man():null;if(junk.some(b=>b.keep&&!b.sleep&&b!==grab&&Math.hypot(b.u,b.v)>170&&Math.abs(b.x-fox.x)<46&&b.y>G-70))yield*leap(fox.x,40,.42);
      if(held){const q=rest();if(Math.abs(q.x-fox.x)>14)yield*run(()=>rest().x)}
      else if(m?.b.length===3&&!m.hat&&!ball){yield*wait(.35);if(man()===m)yield*dress()}
      else if(on&&!calm()&&!ball&&!grab&&!messy()&&(!m||m.b.length<3)&&now>later&&deep((L+R)/2)>2.4)yield*make();
      else if(fox.poke){fox.poke=false;yield*leap(fox.x,24,.36)}
      else if(!ball){const q=rest();if(Math.abs(q.x-fox.x)>5)yield*run(()=>rest().x);fox.d=q.d}
      yield}}

  const draw=()=>{const p=px(),B=p?pix:soft,o=fox&&look();const key=on||fade>0?"":o?o.key+[G,L,R,col.dark].join():"-";if(key&&key===seen)return;seen=key;g.setTransform(dpr,0,0,dpr,0,0);g.clearRect(0,0,W,H);
    if(fade>0&&R>L){g.globalAlpha=fade;if(p)for(let x=0;x<R-L;x+=U){const h=Math.round(deep(L+x)/U),y=s(edge(L+x)),X=L+x;if(h>0){g.fillStyle=col.sn;g.fillRect(X,G+y-h*U+1,U,h*U);g.fillStyle=col.dark?col.hi:col.ed;g.fillRect(X,G+y-h*U+1,U,U)}}
      else{g.beginPath();g.moveTo(L,G+20);for(let x=L;x<=R;x+=2)g.lineTo(x,G+1+edge(x)-(deep(x-3)+deep(x)+deep(x+3))/3);g.strokeStyle=col.ed;g.lineWidth=1;if(!col.dark)g.stroke();for(let x=R;x>=L;x-=2)g.lineTo(x,G+1+edge(x));g.closePath();const q=g.createLinearGradient(0,G-12,0,G+2);q.addColorStop(0,col.hi);q.addColorStop(1,col.sh);g.fillStyle=q;g.fill()}
      for(const m of men())B.man(m,(m===held?.m&&held.go?held.y:ground(at(m))+2)-Math.sin(Math.PI*m.hop)*14,.55+.45*Math.sin(m.pop*Math.PI/2));
      for(const b of junk){g.globalAlpha=fade*(b.k==="ball"?1:Math.min(1,b.l*2));B[b.part||b.k](b.x,b.y,b.k==="ball"?b.r*b.l:b.r,b.a)}g.globalAlpha=fade;
      if(ball)B.ball(ball.x,ball.y??ground(ball.x)-ball.r*.9+2,ball.r,ball.a)}
    if(o&&R>L){g.globalAlpha=1;o.draw()}
    g.fillStyle=col.fl;for(const f of F){g.globalAlpha=fade*(col.dark?.2+f.z*.6:.35+f.z*.6);if(p){const x=s(f.x),y=s(f.y);if(f.z>.975){g.fillRect(x-2,y,6,2);g.fillRect(x,y-2,2,6)}else{const n=f.z>.9?4:2;g.fillRect(x,y,n,n)}}
      else if(f.z>.94){g.strokeStyle=col.fl;g.lineWidth=1.1;g.lineCap="round";g.beginPath();for(let i=0;i<6;i++){const a=f.a*.35+i*Math.PI/3,c=Math.cos(a),n=Math.sin(a),q=4.6;g.moveTo(f.x,f.y);g.lineTo(f.x+c*q,f.y+n*q);for(const d of[-.6,.6]){g.moveTo(f.x+c*q*.55,f.y+n*q*.55);g.lineTo(f.x+c*q*.55+Math.cos(a+d)*q*.38,f.y+n*q*.55+Math.sin(a+d)*q*.38)}}g.stroke()}else{g.beginPath();g.arc(f.x,f.y,f.r,0,7);g.fill()}}
    g.fillStyle=col.dark?col.hi:col.ed;for(const f of puff){g.globalAlpha=fade*Math.max(0,f.l);if(p)g.fillRect(s(f.x),s(f.y),U,U);else{g.beginPath();g.arc(f.x,f.y,f.r,0,7);g.fill()}}g.globalAlpha=1};

  const lively=()=>ball||held||grab||junk.some(b=>!b.sleep)||now<quick||fox&&(fox.pose!=="sit"||fox.up>0||fox.hat);
  const plan=()=>{if(raf||timer||document.hidden)return;if(!on&&fade<=0&&!lively())timer=setTimeout(()=>{timer=0;raf=requestAnimationFrame(frame)},120);else raf=requestAnimationFrame(frame)};
  const frame=t=>{raf=0;if(document.hidden)return;now=t/1000;const p=px();if(on&&t-tick<(lively()?0:p?70:cur?.running?45:15))return plan();tick=t;const dt=Math.min(.09,(t-last)/1000||.016);last=t;if(!(frame.n=((frame.n||0)+1)%20)||!col)color();
    measure();fade=calm()?+on:clamp(fade+(on?dt*2:-dt*2.4),0,1);if(on||fade>0){fall(dt);if(junk.some(b=>!b.sleep))for(let k=Math.round(dt*240);k-->0&&junk.length;)ticks(1/240);mine(dt)}if(messy())later=Math.max(later,now+2.5);
    if(!p||!(R>L)){fox=mind=null}else{if(!fox){fox={x:rest().x,up:0,at:null,d:rest().d,t:0,pose:"sit",hat:false};mind=live()}step=dt;fox.t+=dt;if(calm()){Object.assign(fox,rest(),{pose:"sit",up:0,hat:false});if(man()?.b.length===3)man().hat=true}else mind.next()}
    draw();if(!on&&fade<=0){F=[];puff=[];junk=[];laid=false;pile.fill(0);if(!fox)return}if(!calm()||ball||held||grab||junk.some(b=>!b.sleep))plan()};
  const kick=()=>{now=performance.now()/1000;quick=now+.7;if(!on&&fade<=0&&!px()&&!fox)return;clearTimeout(timer);timer=0;if(!raf)last=performance.now();plan()};

  /* то, что держишь: шар растёт, пока катишь его по снегу; снеговик тянется за мышкой */
  const mine=dt=>{if(grab){const b=grab,d=Math.abs(b.x-(b.px??b.x));b.px=b.x;b.sleep=false;later=now+8;b.ty=level(b.tx,b.raw,b.g);if(b.k==="ball"&&b.x>L+14&&b.x<R-14&&b.y+b.g>G-5&&d>.2){b.w=0;b.a+=(b.x-b.p0)/b.r;if(b.r<17)size(b,Math.min(17,b.r+d*(deep(b.x)>1.5?.055:.014)));scoop(b.x,b.r)}b.p0=b.x}
    if(held?.go){const h=held,m=h.m,k=Math.min(1,dt*24),x=at(m),y=h.y;m.x+=((h.tx-L)/(R-L)-m.x)*k;h.y+=(h.ty-y)*k;h.u+=((at(m)-x)/dt-h.u)*.45;h.v+=((h.y-y)/dt-h.v)*.45}
    for(const b of junk)if(b.keep&&b!==grab&&!b.sleep&&Math.hypot(b.u,b.v)<430&&settle(b,8))break;
    const l=junk.filter(b=>b.keep&&b!==grab);if(l.length>8)l[0].keep=false};
  const spotAt=e=>{if(!(R>L)||document.querySelector("dialog[open]"))return null;const b=view(),x=e.clientX-b.left,y=e.clientY-b.top;if(fox&&!fox.up&&fox.at==null&&fox.pose==="sit"&&Math.abs(x-fox.x)<24&&y<G&&y>ground(fox.x)-48)return{fox:true,x,y};if(!on)return null;
    const j=junk.findLast(b=>(b.k==="ball"||b.k==="hat")&&b.l>.5&&Math.hypot(b.x-x,b.y-y)<b.r+5);if(j)return{j,x,y};const m=man();if(m&&Math.abs(x-at(m))<Math.max(...m.b)+5&&y<ground(at(m))+3&&y>ground(at(m))-tall(m)-(m.hat?12:3))return{m,x,y};return x>L+10&&x<R-10&&y>G-15&&y<G+3?{x,y}:null};
  const busy=e=>e.target.closest?.("button,a,input,textarea,select,summary,.pop");
  const level=(x,y,r)=>x>L-8&&x<R+8?Math.min(y,G-1-r+(x<L+20||x>R-20?14:0)):y;
  main.addEventListener("pointerdown",e=>{if(e.button||held||grab||busy(e))return;const q=spotAt(e);if(!q)return;e.preventDefault();e.stopPropagation();if(q.fox){fox.poke=true;return kick()}main.setPointerCapture(e.pointerId);
    if(q.m){const y=ground(at(q.m))+2;held={m:q.m,dx:q.x-at(q.m),dy:q.y-y,x0:q.x,y0:q.y,y,tx:at(q.m),ty:y,u:0,v:0,go:false}}
    else{let b=q.j;if(!b)junk.push(b=thing("ball",q.x,G-6,5));b.keep=true;b.melt=b.sleep=false;b.l=1;b.part="";b.px=b.x;b.dx=q.j?q.x-b.x:0;b.dy=q.j?q.y-b.y:0;b.p0=b.x;b.tx=b.x;b.ty=b.raw=b.y;grab=b}kick()},true);
  main.addEventListener("pointermove",e=>{const b=view(),x=e.clientX-b.left,y=e.clientY-b.top;if(grab){grab.tx=x-grab.dx;grab.raw=y-grab.dy}else if(held){if(Math.hypot(x-held.x0,y-held.y0)>4)held.go=true;held.tx=x-held.dx;held.ty=level(held.tx,y-held.dy,-3)}else{const q=!busy(e)&&spotAt(e);main.style.cursor=q?q.fox?"pointer":"grab":"";return}main.style.cursor="grabbing";kick()});
  /* отпустил спокойно: поставил; отпустил на ходу: бросил */
  const up=e=>{main.style.cursor="";if(grab){const b=grab;grab=null;b.still=0;if(e.type==="pointercancel")b.u=b.v=0;const v=Math.hypot(b.u,b.v),k=Math.min(1,1300/(v||1));b.u*=k;b.v*=k;if(b.touch&&b.k==="ball")b.w=b.u/b.r;if(v<320)settle(b,20)}
    else if(held){const h=held,m=h.m,g0=ground(at(m))+2;held=null;if(!h.go)m.hop=.6;else if(g0-h.y<34&&Math.hypot(h.u,h.v)<420&&at(m)>L+10&&at(m)<R-10)m.x=clamp(m.x,.03,.97);else crash(m,h.y,{u:clamp(h.u,-1300,1300),v:clamp(h.v,-1300,900)});save()}else return;kick()};
  main.addEventListener("pointerup",up);main.addEventListener("pointercancel",up);
  /* то же самое без мыши: в «Коде» лиса начинает сразу, в «Чате» снеговик встаёт готовым */
  const build=()=>{if(!on)set(true);measure();if(!(R>L)||man()?.b.length>=3)return;if(px()&&!calm()){later=0;pile=pile.map((h,i)=>Math.max(h,most(i)*.6))}else{let m=man();if(!m)men().push(m={x:.86,b:[],hop:0,pop:0});while(m.b.length<3)m.b.push(SIZE[m.b.length]);m.hop=1;m.pop=0;m.hat=true;save();burst(at(m),ground(at(m))-40,16)}kick()};
  const set=v=>{on=v;mem("snow",v?"1":"");btn.setAttribute("aria-pressed",v);btn.title=v?"Выключить снег":"Включить снег";if(v)later=performance.now()/1000+1.5;else{ball=held=grab=null;main.style.cursor="";if(fox){fox.hat=false;fox.up=0;mind=live()}}color();kick()};
  btn.onclick=()=>set(!on);new ResizeObserver(kick).observe(main);new ResizeObserver(kick).observe(box);document.addEventListener("visibilitychange",kick);
  let was=px();window.onlook=()=>{if(px()!==was){was=px();ball=held=grab=fox=mind=at0=null;junk=[];later=now+1.5}color();seen="";kick()};if(mem("snow")==="1")set(true);else kick();
  return{set,build,peek:()=>({on,n:F.length,men:men().map(m=>m.b.length),hat:!!man()?.hat,fox:fox&&{pose:fox.pose,x:fox.x,up:fox.up,at:fox.at,hat:fox.hat},rolling:!!ball,grab:!!grab,balls:junk.filter(b=>b.keep).map(b=>({x:b.x,y:b.y,r:+b.r.toFixed(1),sleep:!!b.sleep})),junk:junk.map(b=>[b.part||b.k,Math.round(b.x),Math.round(b.y-G)]),x:man()?at(man()):0,deep:Math.max(0,...pile),L,R,G,fade})}})();
