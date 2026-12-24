// A pair of travelling ribbons. Particles follow the same surface as the filaments.
(() => {
 const canvas=document.querySelector("canvas"), g=canvas.getContext("2d");
 const field=document.createElement("canvas"), bg=field.getContext("2d");
 const reduce=matchMedia("(prefers-reduced-motion: reduce)");
 const tau=2*Math.PI, sin=Math.sin, cos=Math.cos;
 let w,h,dpr,frame,last=0,phase=0,particles=[],inView=true;
 function glow(c,x,y,r,color){
   const l=c.createRadialGradient(x,y,0,x,y,r);
   l.addColorStop(0,color);l.addColorStop(1,"transparent");
   c.fillStyle=l;c.fillRect(x-r,y-r,2*r,2*r);
 }
 function size(){
   w=canvas.clientWidth;h=canvas.clientHeight;
   dpr=Math.min(2,devicePixelRatio||1,Math.sqrt(4400000/Math.max(1,w*h)));
   field.width=canvas.width=Math.round(w*dpr);
   field.height=canvas.height=Math.round(h*dpr);
   bg.scale(dpr,dpr);
   let seed=1337;
   const rnd=()=>((seed=Math.imul(seed,1664525)+1013904223>>>0)/4294967296);
   glow(bg,w*.5,h*.49,Math.min(w*.74,h*.64),"#072978");
   for(let i=0;i<w*1.6;i++){
     const x=rnd()*w,y=rnd()*h,r=.18+rnd()**7*1.34;
     if(r>1.31) glow(bg,x,y,14,"#208bed99");
     bg.fillStyle="rgba(180,218,255,"+(.12+rnd()*.73)+")";
     bg.beginPath();bg.arc(x,y,r,0,tau);bg.fill();
   }
   particles=Array.from({length:Math.min(4200,w*4)},()=>[rnd(),rnd(),(rnd()-.5)*rnd()**4,rnd(),rnd()*tau]);
   paint();
 }
 function paint(){
   if(!w||!h)return;
   g.setTransform(1,0,0,1,0,0);g.globalCompositeOperation="source-over";
   g.clearRect(0,0,canvas.width,canvas.height);g.drawImage(field,0,0);
   g.setTransform(dpr,0,0,dpr,w*dpr/2,h*dpr*.505);
   g.globalCompositeOperation="lighter";
   const amp=Math.min(h*.22,168), span=Math.max(w,700), steps=Math.ceil(w/6);
   for(let band=0;band<2;band++){
     const t=phase*(band?-.43:.54)+band*2.67;
     const columns=[];
     for(let i=0;i<=steps;i++){
       const u=(i/steps-.5)*w/span, a=u*8.4+t+.36*sin(5*u+t*.8);
       columns.push([amp*(.58*sin(a)+.19*sin(13*u-t*.71)-u*.76),amp*(.65*cos(a-.54)+.24*sin(9*u+t*.69)),amp*.17*sin(15*u+t*1.16)]);
     }
     const at=(c,v)=>c[0]+c[1]*v+c[2]*(1-v*v);
     const gradient=g.createLinearGradient(-w/2,0,w/2,0);
     const tones=band?["#965aff","#456fff","#a368ff","#284dff"]:["#138bff","#23dfff","#207cff","#72faff"];
     tones.forEach((color,i)=>gradient.addColorStop(i/3,color));
     g.strokeStyle=gradient;
     for(let j=0;j<=62;j++){
       const v=sin((j/62-.5)*Math.PI);
       g.lineWidth=(j===0||j===62)?1.2:.72;
       g.globalAlpha=.096+.085*v*v;
       g.beginPath();
       for(let i=0;i<=steps;i++)g.lineTo((i/steps-.5)*w,at(columns[i],v));
       g.stroke();
       if(j%10===0){g.lineWidth=12;g.globalAlpha=.025;g.stroke()}
     }
     g.fillStyle=band?"#9986ff":"#67ebff";
     for(const [x,v,offset,r,delay] of particles){
       const f=((x+t*.018*(.65+r))%1+1)%1, pos=f*steps, i=Math.floor(pos), k=pos-i;
       const depth=sin((v-.5)*Math.PI+.28*sin(t+delay));
       const y=at(columns[i],depth)*(1-k)+at(columns[i+1],depth)*k+offset*amp*.85;
       g.globalAlpha=.34+.26*sin(phase*1.6+delay);const sz=.36+1.26*r*r;
       g.fillRect((f-.5)*w,y,sz,sz);
     }
   }
   g.globalAlpha=1;
   for(let i=0;i<3;i++){
     g.save();g.rotate(-.23+i*.19+.025*sin(phase*.31+i));
     const rx=Math.min(w*.43,h*.66)+i*24, ry=h*.137+i*13;
     g.strokeStyle="#69bcff34";g.lineWidth=.8;g.beginPath();g.ellipse(0,0,rx,ry,0,0,tau);g.stroke();
     const a=[3.8,.3,2.68][i]+phase*(i===1?-.102:.071),x=cos(a)*rx,y=sin(a)*ry;
     glow(g,x,y,26,"#147fff");g.fillStyle="#e5fbff";g.beginPath();g.arc(x,y,2.8,0,tau);g.fill();g.restore();
   }
 }
 function loop(now){
   if(now-last>=1000/48){phase+=Math.min(60,now-last) / 1000;last=now;paint()}
   frame=requestAnimationFrame(loop);
 }
 function sync(){
   cancelAnimationFrame(frame);
   if(!reduce.matches&&!document.hidden&&inView){last=performance.now();frame=requestAnimationFrame(loop)}
 }
 new ResizeObserver(size).observe(canvas);
 new IntersectionObserver(([entry])=>{inView=entry.isIntersecting;sync()}).observe(canvas);
 document.addEventListener("visibilitychange",sync);reduce.addEventListener("change",sync);
 size();sync();
})();
