package main

// Page assets the shop shares with nx-baas's own pages, copied rather than shared: they are
// page content that may diverge per page. logoDataURI and pageCSS are link.go's, footerJS is
// nso.go's (the console's own button bar, through window.nx.footer).

const logoDataURI = "data:image/svg+xml;base64,PHN2ZyB4bWxucz0iaHR0cDovL3d3dy53My5vcmcvMjAwMC9zdmciIHZpZXdCb3g9IjAgMCAxMjggMTI4IiBmaWxsPSJub25lIj4KICA8cmVjdCB3aWR0aD0iMTI4IiBoZWlnaHQ9IjEyOCIgcng9IjMyIiBmaWxsPSIjZjVmN2Y5Ii8+CiAgPGcgdHJhbnNmb3JtPSJ0cmFuc2xhdGUoMTIgMTIpIHNjYWxlKC44MTI1KSI+CiAgPGcgdHJhbnNmb3JtPSJyb3RhdGUoLTM1IDY0IDY0KSI+PHBhdGggZmlsbD0iIzAwN2Q3OSIgZD0iTTYwIDZINjlDOTIgNiAxMTEgMTkgMTE5IDM5SDkyQzg2IDMyIDc4IDI5IDY4IDI5SDYwQzM5IDI5IDI4IDQxIDI4IDYyVjgySDVWNjJDNSAyOCAyNiA2IDYwIDZaIi8+PHBhdGggZmlsbD0iIzE0MjkzOCIgdHJhbnNmb3JtPSJyb3RhdGUoMTgwIDY0IDY0KSIgZD0iTTYwIDZINjlDOTIgNiAxMTEgMTkgMTE5IDM5SDkyQzg2IDMyIDc4IDI5IDY4IDI5SDYwQzM5IDI5IDI4IDQxIDI4IDYyVjgySDVWNjJDNSAyOCAyNiA2IDYwIDZaIi8+PGNpcmNsZSBjeD0iNDkiIGN5PSI2NCIgcj0iMTAuNSIgZmlsbD0iIzAwN2Q3OSIvPjxjaXJjbGUgY3g9Ijc5IiBjeT0iNjQiIHI9IjEwLjUiIGZpbGw9IiMxNDI5MzgiLz48L2c+CiAgPC9nPgo8L3N2Zz4="

const pageCSS = `
/* Relay tokens shared with the website, inlined for offline console browsers. */
:root{color-scheme:light dark;--paper:#f5f7f9;--paper-2:#e7ecf3;--raised:#ffffff;--sunk:#dde4ee;--ink:#142938;--ink-2:#334155;--muted:#506374;--faint:#8c99ad;
--line:#dce3ed;--line-2:#c2ccdb;--cursor:#007d79;--cursor-2:#53d3c4;
--accent:#006e6a;--accent-2:#007d79;--accent-weak:#e0f5f1;--accent-line:#a6dcd5;--on-accent:#fff;
--ok:#0d8a4b;--ok-weak:#e3f7ec;--ok-line:#a7e3c3;--bad:#dc2626;--bad-weak:#feecec;--bad-line:#f7bcbc;
--warn:#b45309;--warn-weak:#fef5e1;--warn-line:#f5d694;
--shadow-sm:0 1px 2px rgba(15,23,42,.05);--shadow:0 1px 2px rgba(15,23,42,.05),0 8px 20px -10px rgba(15,23,42,.18);--r:14px}
@media (prefers-color-scheme:dark){:root{--paper:#0b1c29;--paper-2:#151c28;--raised:#142938;--sunk:#0a0e15;--ink:#f1f5f9;--ink-2:#cbd5e1;--muted:#8b9bb2;--faint:#5f6f86;
--line:#243044;--line-2:#33435d;--cursor:#53d3c4;--cursor-2:#92ebdc;
--accent:#53d3c4;--accent-2:#92ebdc;--accent-weak:#103635;--accent-line:#24635f;--on-accent:#0b1c29;
--ok:#34d399;--ok-weak:#0f2c23;--ok-line:#1d5744;--bad:#fb7185;--bad-weak:#331620;--bad-line:#6b2638;
--warn:#fbbf24;--warn-weak:#33260f;--warn-line:#694c1a;
--shadow-sm:0 1px 2px rgba(0,0,0,.35);--shadow:0 2px 4px rgba(0,0,0,.32),0 10px 24px -10px rgba(0,0,0,.65)}}
*{box-sizing:border-box}
body{margin:0;background:var(--paper);color:var(--ink);
font:16px/1.5 system-ui,-apple-system,"Segoe UI",Roboto,sans-serif;
display:flex;justify-content:center;padding:24px 16px 40px}
main{width:100%;max-width:34rem}
h1{font-size:clamp(1.5rem,5vw,1.8rem);line-height:1.2;letter-spacing:-0.02em;margin:0 0 6px;font-weight:650}
p{color:var(--muted);margin:0 0 20px}
strong{color:var(--ink)}
.brand{display:flex;align-items:center;gap:10px;font-weight:700;margin-bottom:24px;color:var(--ink)}
.brand img{width:36px;height:36px}
.brand{font-size:1.3rem;letter-spacing:-.04em;font-weight:800}
.card{--ring-gap:var(--raised);background:var(--raised);border:1px solid var(--line);border-radius:var(--r);padding:20px;margin-bottom:16px;box-shadow:var(--shadow-sm)}
/* The code is the whole point of the screen it appears on: as large as it can
   be without wrapping on a narrow phone. */
.code{font:600 clamp(1.8rem,9vw,2.4rem)/1 ui-monospace,SFMono-Regular,Menlo,monospace;
letter-spacing:0.16em;color:var(--accent);background:var(--accent-weak);
border:1px solid var(--accent-line);border-radius:10px;padding:16px 18px;display:inline-block}
.qr{background:#fff;padding:12px;border-radius:10px;display:inline-block;line-height:0}
.qr img{width:min(220px,60vw);height:auto;aspect-ratio:1}
.split{display:flex;gap:20px;flex-wrap:wrap;align-items:center}
label{display:block;font-size:0.92rem;color:var(--ink-2);margin:14px 0 6px}
/* 44px tall and never under 16px: a smaller field makes iOS zoom on focus and
   leaves the page scrolled sideways. */
input{width:100%;min-height:44px;padding:0.65rem 0.8rem;font:inherit;font-size:max(1rem,16px);
color:var(--ink);background:var(--paper-2);border:1px solid var(--line-2);border-radius:12px}
button{margin-top:18px;min-height:44px;padding:0.7rem 1.1rem;font:inherit;font-weight:600;
color:var(--on-accent);background:var(--accent);border:1px solid var(--accent);border-radius:999px;
cursor:pointer;width:100%}
button.ghost{background:transparent;border-color:var(--line-2);color:var(--ink);margin-top:10px}
/* The selection cursor: a gap in the page's own colour, then the cyan ring. A D-pad moves focus,
   so :focus is what the player sees as the cursor; hover selects for a pointer. Inside a card the
   gap is the card's colour (--ring-gap). It breathes between two cyans where motion is welcome. */
a:focus,button:hover,button:focus,summary:focus,input:focus{outline:none;box-shadow:0 0 0 3px var(--ring-gap,var(--paper)),0 0 0 7px var(--cursor)}
a:focus,summary:focus{border-radius:8px}
input:focus{border-color:var(--cursor);background:var(--raised)}
@keyframes breathe{50%{box-shadow:0 0 0 3px var(--ring-gap,var(--paper)),0 0 0 7px var(--cursor-2)}}
@media (prefers-reduced-motion:no-preference){a:focus,button:hover,button:focus,summary:focus{animation:breathe 1.6s ease-in-out infinite}}
@media (prefers-color-scheme:dark){.card{border-color:transparent}}
/* One row, tinted by state, with a pill on the right — the same shape the
   status page uses, so the two read as one product. */
.row{display:flex;align-items:center;gap:0.75rem;padding:0.9rem 1rem;border-radius:12px;
border:1px solid var(--line);background:var(--raised);margin-bottom:0.6rem}
.row .name{font-weight:600;overflow-wrap:anywhere}
.row .pill{margin-left:auto;flex:none;white-space:nowrap;display:inline-flex;align-items:center;
gap:0.4rem;padding:0.3rem 0.7rem;border-radius:999px;font-size:0.85rem;font-weight:600;
background:transparent;border:1px solid var(--line-2);color:var(--muted)}
.row .pill::before{content:"";width:0.45rem;height:0.45rem;border-radius:50%;background:currentColor}
.row.ok{background:var(--ok-weak);border-color:var(--ok-line)}
.row.ok .pill{border-color:var(--ok-line);color:var(--ok)}
.row.bad{background:var(--bad-weak);border-color:var(--bad-line)}
.row.bad .pill{border-color:var(--bad-line);color:var(--bad)}
.err{color:var(--bad);margin:0 0 12px}
.ok{color:var(--ok)}
.steps{margin:0;padding-left:1.2em;color:var(--muted)}
.steps li{margin:6px 0}
hr{border:0;border-top:1px solid var(--line);margin:24px 0}
details summary{color:var(--muted);cursor:pointer;min-height:44px;display:flex;align-items:center}

/* The console browser: a television, read from a sofa, driven with a stick.
   Everything is bigger, the two halves sit side by side because a 720p screen
   is wide and short, and focus is visible because there is no pointer to tell
   you where you are. Televisions also crop their edges, so nothing important
   goes near them. */
body.console{font-size:20px;padding:40px 56px;align-items:flex-start}
.console main{max-width:66rem}
.console h1{font-size:2.5rem;margin-bottom:10px}
.console p{font-size:1.05rem}
.console .brand{font-size:1.3rem;margin-bottom:28px}
.console .brand img{width:36px;height:36px}
.console .card{padding:28px}
.console .split{flex-wrap:nowrap;gap:40px;align-items:flex-start}
.console .qr img{width:300px}
/* The code is read across a room: it is the largest thing on the screen. */
.console .code{font-size:3.2rem;letter-spacing:0.2em;padding:20px 26px}
.console .steps{font-size:1.05rem;line-height:1.7}
.console .steps li{margin:10px 0}
.console button{width:auto;min-height:60px;padding:0.85rem 1.8rem;font-size:1.05rem;margin-top:0}
.console #confirm{display:flex;gap:16px;margin-top:22px}
.console #confirm[hidden]{display:none}
.console label{font-size:1rem}
.console input{min-height:52px;font-size:1.05rem}
/* No pointer: the cursor ring above announces the focused control. */
@media (max-width:900px){
  .console .split{flex-wrap:wrap;gap:24px}
  body.console{padding:24px 20px;font-size:18px}
  .console .qr img{width:min(240px,60vw)}
}
`

// footerJS drives the console's own button bar through window.nx.footer (the web applet's
// footer API: setAssign(button, label, callback) and unsetAssign(button)). Only Confirm and
// Back are shown, as on Nintendo's pages: the browser's End (X) and zoom (R/L) assignments are
// removed, and L/R are given to the page when it wants them. Nothing here is confirmed on
// 22.5.0 hardware, so what the footer object offers and every call's outcome are reported.
const footerJS = `
function nxFooterSetup(handlers,rep){
 var f=window.nx&&window.nx.footer;
 var out={event:'footer',present:!!f,keys:[],calls:{}};
 if(!f){rep(out);return;}
 try{for(var k in f){out.keys.push(k);}}catch(e){}
 function call(name,args){try{var r=f[name].apply(f,args);out.calls[name+'('+args[0]+')']=String(r);}catch(e){out.calls[name+'('+args[0]+')']='!'+String(e);}}
 var drop=['X','Y','L','R','ZL','ZR','Plus','Minus'];
 for(var i=0;i<drop.length;i++){if(!handlers[drop[i]]&&typeof(f.unsetAssign)==='function'){call('unsetAssign',[drop[i]]);}}
 if(typeof(f.setAssign)==='function'){
  call('setAssign',['A','Confirm',function(){var e=document.activeElement;if(e&&e.click){e.click();}}]);
  for(var b in handlers){call('setAssign',[b,b==='B'?'Back':'',handlers[b]]);}
 }
 rep(out);
}
`
