// Only UI literals and the initial static page are translated. Never inspect form values.
window.appTranslator = async function(data, url, page) {
  let language;
  try {language=JSON.parse(new URLSearchParams(data).get('user')).language_code} catch {}
  language=language||navigator.language||'en';
  const controller=new AbortController(), timer=setTimeout(()=>controller.abort(),3500);
  let table={};
  try {
    if(!/^en(-|$)/i.test(language)){
      const response=await fetch(url+'?lang='+encodeURIComponent(language),{signal:controller.signal,credentials:'omit'});
      if(response.ok)table=await response.json();
    }
  }catch{}finally{clearTimeout(timer)}
  document.documentElement.lang=Object.keys(table).length?language:'en';
  document.documentElement.dir=/^(ar|fa|he|iw)(-|$)/i.test(document.documentElement.lang)?'rtl':'ltr';
  const tr=value=>{
    if(typeof value!=='string')return value;
    const key=value.trim().replace(/^[^a-zA-Z0-9/@]+/u,'').trim();
    return key&&Object.prototype.hasOwnProperty.call(table,key)?value.replace(key,()=>table[key]):value;
  };
  if(page){
    const walker=document.createTreeWalker(document.body,NodeFilter.SHOW_TEXT);
    while(walker.nextNode()){
      const node=walker.currentNode;
      if(!node.parentElement.closest('script,style,code,pre,textarea,svg,[translate=no]'))node.nodeValue=tr(node.nodeValue);
    }
    for(const node of document.querySelectorAll('[placeholder],[title],[aria-label]')){
      for(const key of ['placeholder','title','aria-label'])if(node.hasAttribute(key))node.setAttribute(key,tr(node.getAttribute(key)));
    }
  }
  window.translateUI=tr;
  return tr;
};
