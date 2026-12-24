(async () => {
 const app=window.MiniApp,ui=window.UI,h=ui.h;
  const tr=await window.appTranslator(app.initData,"../locale");
 const call=(method,params={},data)=>app.api('../api/stickers/',method,'packs?'+new URLSearchParams(params),data);
 const button=(text,onclick)=>h('button',{class:'btn',type:'button',text,onclick});
 function home(root){
  root.classList.add('studio-screen');
  root.append(ui.hero('sticker',tr('Stickers'),tr('Turn photos into stickers or custom emoji.')));
  const search=h('input',{type:'search',placeholder:tr('Search'),'aria-label':tr('Search')});
  const bar=h('label',{class:'search',hidden:true},[ui.icon('search',''),search]);
  root.append(bar,ui.list([
    ui.row({icon:'sticker',title:tr('New stickers'),cls:'link',chevron:true,onclick:()=>ui.push(edit,{})}),
    ui.row({icon:'smile',title:tr('New emoji'),cls:'link',chevron:true,onclick:()=>ui.push(edit,{emoji:true})})
  ]));
  const content=root.appendChild(h('div'));
  ui.load(content,()=>call('GET'),({packs,total})=>{
    const list=ui.list([]);
    const count=h('span',{class:'studio-count'});
    content.append(ui.sectionTitle(tr('My packs'),count),list);
    bar.hidden=packs.length<4;
    const covers=new Map();
    async function loadCover(el){
      const key=el.dataset.pack;
      try{
        if(!covers.has(key))covers.set(key,call('GET',{cover:key}));
        const {url}=await covers.get(key);
        if(!url)return;
        const img=h('img',{class:'studio-cover',alt:'',src:url});
        await img.decode();
        el.replaceChildren(img);el.className='avatar studio-art';
      }catch{covers.delete(key)}
    }
    const observer=window.IntersectionObserver&&new IntersectionObserver(entries=>{
      for(const e of entries)if(e.isIntersecting){observer.unobserve(e.target);loadCover(e.target)}
    },{rootMargin:'80px'});
    function cover(p){
      const el=ui.avatar(p.title,p.name);el.dataset.pack=p.name;
      if(observer)observer.observe(el);else loadCover(el);
      return el;
    }
    function draw(){
      if(observer)observer.disconnect();
      const q=search.value.trim().toLowerCase();
      const visible=packs.filter(p=>(p.title+' '+p.name).toLowerCase().includes(q));
      count.textContent=String(q?visible.length:total);
      list.replaceChildren(...visible.map(p=>ui.row({
        avatar:cover(p),title:p.title,sub:p.name,
        right:h('span',{class:'studio-count'},[ui.icon(p.emoji?'smile':'sticker','ico'),String(p.count)]),
        chevron:true,onclick:()=>ui.push(edit,p)
      })));
      if(!packs.length)list.append(h('div',{class:'studio-empty'},[ui.icon('folder'),tr('Your packs will appear here.')]));
    }
    search.oninput=draw;draw();
  });
 }
 function edit(root,p){
  root.classList.add('studio-screen','sticker-editor');
  const dim=512;
  const title=ui.field({value:p.title||'',placeholder:tr('Pack title'),max:64});
  const name=ui.field({value:p.name||'',placeholder:'Short_name',max:64});
  const emoji=ui.field({value:'✨',placeholder:tr('Matching emoji'),max:12});
  const picker=h('input',{type:'file',accept:'image/jpeg,image/png,image/webp',hidden:true});
  const canvas=h('canvas',{width:dim,height:dim,class:'pack-preview'});
  const g=canvas.getContext('2d'), zoom=h('input',{type:'range',min:10,max:350,value:100,'aria-label':tr('Sticker size')});
  const stage=h('div',{class:'studio-pad'},[canvas]), label=h('output',{text:'100%'});
  const tools=h('div',{class:'studio-controls',hidden:true});
  const caption=h('input',{placeholder:tr('Add text or emoji'),maxlength:28});
  const motion=h('input',{type:'file',hidden:true,accept:'.tgs,.webm,video/webm'});
  const zip=h('input',{type:'file',hidden:true,accept:'.zip'});
  const hint=ui.note(tr('Choose an image, then drag to position and pinch to resize.'));
  let img,archive,original,video,adaptive=!!p.adaptive,x=0,y=0,angle=0,border=false,serial=0,saving=false;
  const points=new Map();
  function draw(){
    g.clearRect(0,0,dim,dim);
    if(!img)return;
    const k=dim/Math.max(img.width,img.height)*zoom.value/100;
    label.textContent=zoom.value+'%';
    g.save();g.translate(dim/2+x,dim/2+y);g.rotate(angle);
    g.scale(k,k);g.imageSmoothingQuality='high';
    if(border){
      const r=dim*.025/k;
      for(let i=0;i<32;i++){
        const a=i*Math.PI/16;
        g.drawImage(img,-img.width/2+r*Math.cos(a),-img.height/2+r*Math.sin(a));
      }
      g.globalCompositeOperation='source-in';g.fillStyle='#fff';g.fillRect(-dim/k*4,-dim/k*4,dim/k*8,dim/k*8);g.globalCompositeOperation='source-over';
    }
    g.drawImage(img,-img.width/2,-img.height/2);g.restore();
    if(caption.value){
      g.font='800 '+dim*.115+'px system-ui';g.textAlign='center';g.fillStyle='white';g.strokeStyle='#101521';g.lineJoin='round';g.lineWidth=dim*.018;
      g.strokeText(caption.value,dim/2,dim*.88,dim*.9);g.fillText(caption.value,dim/2,dim*.88,dim*.9);
    }
  }
  function reset(){angle=x=y=0;zoom.value=100;caption.value='';border=false;outline.setAttribute('aria-pressed','false');draw()}
  const outline=button(tr('Outline'),()=>{border=!border;outline.setAttribute('aria-pressed',String(border));draw()});
  caption.oninput=zoom.oninput=draw;
  canvas.onpointerdown=e=>{if(img){canvas.setPointerCapture(e.pointerId);points.set(e.pointerId,e)}};
  canvas.onpointerup=canvas.onpointercancel=canvas.onlostpointercapture=e=>points.delete(e.pointerId);
  canvas.onpointermove=e=>{
    const old=points.get(e.pointerId);if(!old)return;
    const other=[...points.values()].find(v=>v.pointerId!==e.pointerId);
    if(other){
      const d=v=>Math.hypot(v.clientX-other.clientX,v.clientY-other.clientY);
      zoom.value=zoom.value*d(e)/Math.max(1,d(old));
    }else{
      const clamp=v=>Math.min(dim/2,Math.max(-dim/2,v));
      x=clamp(x+(e.clientX-old.clientX)*dim/canvas.clientWidth);y=clamp(y+(e.clientY-old.clientY)*dim/canvas.clientHeight);
    }
    points.set(e.pointerId,e);draw()
  };
  const choose=ui.row({icon:'photo',cls:'link',title:tr('Choose image'),chevron:true,onclick:()=>picker.click()});
  const chooseText=choose.querySelector('.row-title');
  picker.onchange=async()=>{
    const file=picker.files[0];picker.value='';if(!file)return;
    if(file.size>8388608)return app.showAlert(tr('Use an image under 8 MiB.'));
    const ticket=++serial,next=new Image(),url=URL.createObjectURL(file);
    try{
      next.src=url;await next.decode();if(ticket!==serial)return;
      if(next.width*next.height>24000000)throw Error();
      root.classList.add('has-art');archive=video=null;original=file.type==='image/webp'&&Math.max(next.width,next.height)<=512?file:null;img=next;tools.hidden=false;stage.hidden=false;stage.classList.add('loaded');
      chooseText.textContent=tr('Replace');hint.textContent=tr('Drag or pinch to frame your artwork.');reset();
    }catch{app.showAlert(tr('Choose a readable image up to 24 megapixels.'))}finally{URL.revokeObjectURL(url)}
  };
  motion.onchange=()=>{
    const f=motion.files[0];motion.value='';if(!f)return;
    serial++;archive=original=img=null;video=f;tools.hidden=stage.hidden=true;
    root.classList.remove('has-art');chooseText.textContent=tr('Use image');hint.textContent=f.name;
  };
  zip.onchange=()=>{
    const f=zip.files[0];zip.value='';if(!f)return;
    if(f.size>24*1048576)return app.showAlert(tr('Use a ZIP under 24 MiB.'));
    root.classList.remove('has-art');serial++;archive=f;video=original=img=null;stage.hidden=tools.hidden=true;chooseText.textContent=tr('Use image');
    hint.textContent=f.name+' · '+tr('Leave title and short name blank to use pack.json.');
  };
  async function save(action){
    if(saving)return;
    if(!archive&&(!title.input.value.trim()||!name.input.value.trim()))return app.showAlert(tr('Enter a title and short name.'));
    if(action!=='rename'&&(!img&&!archive&&!video||!emoji.input.value.trim()))return app.showAlert(tr('Choose artwork and a matching emoji.'));
    saving=true;ui.busy(true);
    try{
      const unchanged=original&&!x&&!y&&!angle&&!border&&!caption.value&&Number(zoom.value)===100;
      const blob=action==='rename'?{}:archive||video||(unchanged?original:await new Promise(done=>canvas.toBlob(done,'image/png')));
      if(!blob)throw Error(tr('Could not export artwork.'));
      const result=await call('POST',{action,title:title.input.value.trim(),name:name.input.value.trim(),kind:p.emoji?'emoji':'stickers',emoji:emoji.input.value.trim(),zip:archive?'1':'0',adaptive:adaptive?'1':'0'},blob);
      ui.pop();ui.toast(result.count>1?result.count+tr(' items imported'):tr('Pack saved.'));
    }catch(e){app.showAlert(e.message)}finally{saving=false;ui.busy(false)}
  }
  tools.append(h('div',{class:'studio-line'},[zoom,label]),h('div',{class:'studio-line'},[outline,button(tr('Rotate'),()=>{angle+=Math.PI/2;draw()}),button(tr('Reset'),reset)]),caption);
  const actions=ui.list([choose,ui.row({icon:'smile',cls:'link',title:tr('Animation or video'),value:'TGS · WebM',chevron:true,onclick:()=>motion.click()})]);
  if(p.emoji&&!p.name)actions.append(ui.row({icon:'text',title:tr('Adaptive color'),right:ui.switchControl(false,on=>{adaptive=on})}));
  if(!p.name)actions.append(ui.row({icon:'folder',cls:'link',title:tr('Import ZIP'),value:'24 MiB',chevron:true,onclick:()=>zip.click()}));
  stage.hidden=true;
  const heading=p.name?p.title:p.emoji?tr('New emoji pack'):tr('New sticker pack');
  root.append(ui.hero(p.emoji?'smile':'sticker',heading,p.emoji?'100 × 100 px':'512 × 512 px'),
    h('div',{class:'studio-shell'},[stage,tools,actions,picker,motion,zip]),hint,
    ui.sectionTitle(tr('Pack details')));
  ui.labeled(title,tr('Pack title'));
  ui.labeled(name,tr('Short name'));
  ui.labeled(emoji,tr('Matching emoji'));
  root.append(ui.list(p.name?[title,emoji]:[title,name,emoji]));
  if(p.name)root.append(ui.list([ui.row({icon:'text',cls:'link',title:tr('Rename pack'),onclick:()=>save('rename')})]));
  else root.append(ui.note('ZIP · '+(p.emoji?'200':'120')+tr(' maximum. Use separate ZIPs for images, TGS and silent VP9 WebM.')));
  ui.mainButton(p.name?tr('Add to pack'):tr('Create pack'),()=>save(p.name?'add':'create'));
 }
 ui.start(home,{});
})();
