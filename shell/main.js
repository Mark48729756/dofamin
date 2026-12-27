'use strict'
// Окно Дофамина на Electron. Сама работа идёт в ядре (dofamin-core.exe): оболочка его запускает, показывает и закрывает.
const {app,BrowserWindow,Menu,shell,dialog,nativeTheme}=require('electron')
const {spawn,execFile}=require('child_process'),path=require('path'),http=require('http')
if(!app.requestSingleInstanceLock()){app.quit();process.exit(0)}
app.setAppUserModelId('studio.heliotropic.dofamin')
let win=null,core=null,base=null,quitting=false
const coreExe=()=>path.join(process.resourcesPath,'core',process.platform==='win32'?'dofamin-core.exe':'dofamin-core')
function ask(u){return new Promise(r=>{const q=http.get(u+'api/state',{headers:{'X-Dofamin':'1'},timeout:1500},s=>{s.resume();r(s.statusCode===200)});q.on('error',()=>r(false));q.on('timeout',()=>{q.destroy();r(false)})})}
function startCore(){return new Promise((ok,bad)=>{
  core=spawn(coreExe(),['-no-window'],{windowsHide:true,stdio:['ignore','pipe','pipe']});let out=''
  core.stdout.on('data',d=>{out+=d;const m=out.match(/http:\/\/127\.0\.0\.1:\d+\//);if(m&&!base){base=m[0];ok(base)}})
  core.on('error',bad)
  core.on('exit',c=>{if(!base)bad(new Error('ядро закрылось, код '+c));else if(!quitting&&core){core=null;check()}})})}
async function check(){ // ядро закрылось само: если адрес ещё отвечает, это работал другой экземпляр
  if(quitting)return;if(await ask(base))return
  dialog.showErrorBox('Дофамин','Приложение неожиданно закрылось. Открой его снова.');app.quit()}
function open(){
  win=new BrowserWindow({width:1280,height:860,minWidth:420,minHeight:520,title:'Дофамин',show:false,autoHideMenuBar:true,
    backgroundColor:nativeTheme.shouldUseDarkColors?'#212121':'#ffffff',icon:path.join(__dirname,'icon.png'),
    webPreferences:{contextIsolation:true,nodeIntegration:false,sandbox:true,spellcheck:false}})
  const own=u=>u.startsWith(base)
  win.webContents.setWindowOpenHandler(({url})=>{if(/^https?:/.test(url)&&!own(url))shell.openExternal(url);return{action:'deny'}})
  win.webContents.on('will-navigate',(e,url)=>{if(!own(url)){e.preventDefault();if(/^https?:/.test(url))shell.openExternal(url)}})
  win.webContents.session.setPermissionRequestHandler((wc,perm,cb)=>cb(perm==='clipboard-sanitized-write'||perm==='notifications'))
  win.once('ready-to-show',()=>win.show())
  win.on('closed',()=>{win=null})
  win.loadURL(base+'app.html')}
function stopCore(){quitting=true;if(!core||core.exitCode!==null)return
  if(process.platform==='win32')execFile('taskkill',['/pid',String(core.pid),'/T','/F'],{windowsHide:true},()=>{});else core.kill()}
app.on('second-instance',()=>{if(win){if(win.isMinimized())win.restore();win.focus()}})
app.on('window-all-closed',()=>{stopCore();app.quit()})
app.on('before-quit',stopCore)
app.whenReady().then(async()=>{Menu.setApplicationMenu(null)
  try{await startCore()}catch(e){dialog.showErrorBox('Дофамин','Не смог запустить приложение: '+e.message);app.quit();return}
  open()})
