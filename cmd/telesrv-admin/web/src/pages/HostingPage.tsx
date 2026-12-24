import {useState,useEffect} from "react";
import {api,errorMessage} from "../api";
import {ActionButton} from "../components/ActionButton";
import {PageFrame,Alert} from "../components/ui";
type Account={bundle:string;id:number;name:string;state:string;quota:number;used:number;cpu:number;ram:number;run:boolean};
type Listing={mode:string;runtime:{backend:string;python:boolean;node:boolean};users:Account[];approval:boolean;more:boolean};
const flag="TELESRV_SERVERLESS_ENABLED";
export function HostingPage(){
 const [enabled,setEnabled]=useState(false),[data,setData]=useState<Listing>(),[error,setError]=useState(""),[offset,page]=useState(0),[q,search]=useState(""),[revision,reload]=useState(0);
 useEffect(()=>{let active=true;
 const timer=setTimeout(()=>Promise.all([api.hosting<Listing>(offset,q),api.serverEnv()]).then(([rows,env])=>{
 if(!active)return;
 setData(rows);setError("");setEnabled(env.flatMap(g=>g.fields).find(f=>f.key===flag)?.value==="true");
 }).catch(e=>active&&setError(errorMessage(e))),150);
 return ()=>{active=false;clearTimeout(timer)};
 },[offset,q,revision]);
 async function save(body:object){try{await api.saveHosting(body);reload(n=>n+1)}catch(e){setError(errorMessage(e))}}
 return <PageFrame title="Serverless">
 {error&&<Alert>{error}</Alert>}
 {data&&<section className="section-block settings-panel hosting-panel">
 <div className="host-intro"><div><h2>Bot hosting <small className={enabled?"ready":""}>{enabled?"On":"Off"}</small></h2><p>Commands use one JSON file up to 3,500 bytes. Deployments use ZIP packages up to 64 MiB each.</p></div>
<div className="runtime-line"><strong>{data.runtime.backend}</strong>{[["Python",data.runtime.python],["Node.js",data.runtime.node]].map(([name,ok])=><span key={String(name)} className={ok?"ready":""}>{name} · {ok?"Ready":"Unavailable"}</span>)}</div>
<ActionButton path="/api/actions/update-server-env" tone="warn" label={enabled?"Disable hosting":"Enable hosting"} payload={()=>({values:{[flag]:String(!enabled)}})} onDone={()=>reload(n=>n+1)}/></div>
 <label className="host-approval"><input type="checkbox" checked={data.approval} onChange={e=>{if(confirm(e.target.checked?"Require approval for all owners? Unapproved bots will pause.":"Allow hosting for all users except blocked accounts?")){page(0);void save({approval:e.target.checked})}}}/> Require approval for hosting accounts</label>
<h3>Deployment bundles</h3>
<div className="policy-grid">{[
 ["inherit","Standard","All hosting accounts can upload. Code needs permission."],
 ["request","By request","Approve each owner before bundles can run."],
 ["all","Open","Enable bundles and code for new owners. Keep existing account limits."],
 ["closed","Freeze uploads","Keep current deployments running."],
 ["off","Suspend all","Stop bundles and their Mini Apps. Keep commands online."]
].map(([key,title,text])=><button type="button" key={key} aria-pressed={data.mode===key} onClick={()=>{if(key!==data.mode&&confirm("Change deployment policy to "+title+"? "+text))void save({mode:key})}}><strong>{title}</strong>{text}</button>)}</div>
<div className="host-search"><h3>Accounts and limits</h3>
 <input type="search" placeholder="Search by username, name or ID" value={q} onChange={e=>{page(0);search(e.target.value.replace(/^@/,""))}}/></div>
 <p>{data.approval?"Requests and decisions":"All users"} · 1–1024 MiB of deployments per account</p>
 {!data.users.length&&<p>No matching users.</p>}
 {data.users.map(u=><form key={u.id+"-"+revision} onSubmit={e=>{e.preventDefault();const f=new FormData(e.currentTarget);void save({id:u.id,bundle:f.get("bundle"),state:f.get("state"),quota:Number(f.get("quota")),cpu:Number(f.get("cpu")),ram:Number(f.get("ram")),run:f.has("run")})}} className="host-account">
<div className="host-identity"><strong>{u.name || "User"} <small>#{u.id}</small></strong>
 <span>{(u.used/1048576).toFixed(2)} of {u.quota} MiB used</span>
 <progress max={u.quota*1048576} value={u.used} aria-label="Storage used"/></div>
 <label>Storage (MiB)<input name="quota" aria-label="Quota MiB" type="number" min="1" max="1024" required defaultValue={u.quota}/></label>
 <label>CPU (s)<input name="cpu" type="number" min="1" max="5" required defaultValue={u.cpu}/></label>
 <label>RAM (MiB)<input name="ram" type="number" min="320" max="768" required defaultValue={u.ram}/></label>
 <label>Bundles<select name="bundle" defaultValue={u.bundle}><option value="request">Default</option><option value="pending">Pending</option><option value="allowed">Approved</option><option value="blocked">Blocked</option></select></label>
<label>Account<select name="state"  aria-label="Hosting access" defaultValue={u.state}>{data.approval&&<option value="pending">Pending</option>}<option value="allowed">Allowed</option><option value="blocked">Blocked</option></select></label>
 <label className="host-run"><input type="checkbox" name="run" defaultChecked={u.run}/> Allow code</label>
 <button className="btn" type="submit">Save</button></form>)}
 <button className="btn" disabled={!offset} onClick={()=>page(offset-50)}>Previous</button> <button className="btn" disabled={!data.more} onClick={()=>page(offset+50)}>Next</button>
 </section>}</PageFrame>
}
