import { useEffect, useState } from 'react'
import type { FormEvent } from 'react'
import './App.css'
type User = {login:string; role:string}
export default function App(){
 const [user,setUser]=useState<User|null>(null)
 const [login,setLogin]=useState('')
 const [password,setPassword]=useState('')
 const [message,setMessage]=useState('')
 const [busy,setBusy]=useState(false)
 useEffect(()=>{const c=new AbortController();fetch('/api/auth/me',{signal:c.signal}).then(async r=>{if(r.ok)setUser(await r.json());else if(r.status!==401)setMessage('Service unavailable')}).catch(()=>{if(!c.signal.aborted)setMessage('Service unavailable')});return()=>c.abort()},[])
 async function submit(e:FormEvent){e.preventDefault();setBusy(true);setMessage('');try{const r=await fetch('/api/auth/login',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({login,password}),signal:AbortSignal.timeout(10000)});if(!r.ok)throw new Error(r.status===429?'Try again later':'Login failed');setUser(await r.json());setPassword('')}catch(e){setMessage(e instanceof Error?e.message:'Login failed')}finally{setBusy(false)}}
 async function logout(){setBusy(true);try{const r=await fetch('/api/auth/logout',{method:'POST',signal:AbortSignal.timeout(10000)});if(!r.ok)throw new Error();setUser(null)}catch{setMessage('Logout failed')}finally{setBusy(false)}}
 return <main><h1>FoodFlow</h1>{user?<><p>{user.login} ({user.role})</p><button disabled={busy} onClick={logout}>Sign out</button></>:<form onSubmit={submit}><h2>Sign in</h2><label>Login <input autoComplete="username" value={login} onChange={e=>setLogin(e.target.value)} required/></label><label>Password <input type="password" autoComplete="current-password" value={password} onChange={e=>setPassword(e.target.value)} required/></label><button disabled={busy}>Sign in</button></form>}<p role="status">{message}</p></main>
}
