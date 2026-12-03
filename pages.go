package main

// Page assets the shop shares with nx-baas's own pages, copied rather than shared: they are
// page content that may diverge per page. logoDataURI and pageCSS are link.go's, footerJS is
// nso.go's (the console's own button bar, through window.nx.footer).

const logoDataURI = "data:image/svg+xml;base64,PHN2ZyB4bWxucz0iaHR0cDovL3d3dy53My5vcmcvMjAwMC9zdmciIHZpZXdCb3g9IjAgMCA1MTIgNTEyIiBmaWxsPSJub25lIj4gPGRlZnM+IDxsaW5lYXJHcmFkaWVudCBpZD0ib3AtYmciIHgxPSI2OCIgeTE9IjQ0IiB4Mj0iNDQ0IiB5Mj0iNDY4IiBncmFkaWVudFVuaXRzPSJ1c2VyU3BhY2VPblVzZSI+IDxzdG9wIG9mZnNldD0iMCUiIHN0b3AtY29sb3I9IiMyNTYzZWIiLz4gPHN0b3Agb2Zmc2V0PSI1NSUiIHN0b3AtY29sb3I9IiMxZDRlZDgiLz4gPHN0b3Agb2Zmc2V0PSIxMDAlIiBzdG9wLWNvbG9yPSIjMGYyOTY0Ii8+IDwvbGluZWFyR3JhZGllbnQ+IDxsaW5lYXJHcmFkaWVudCBpZD0ib3Atc2lnIiB4MT0iMjUwIiB5MT0iMTIwIiB4Mj0iMzgwIiB5Mj0iMjcwIiBncmFkaWVudFVuaXRzPSJ1c2VyU3BhY2VPblVzZSI+IDxzdG9wIG9mZnNldD0iMCUiIHN0b3AtY29sb3I9IiM3ZWYyZmYiLz4gPHN0b3Agb2Zmc2V0PSIxMDAlIiBzdG9wLWNvbG9yPSIjMDZiNmQ0Ii8+IDwvbGluZWFyR3JhZGllbnQ+IDxsaW5lYXJHcmFkaWVudCBpZD0ib3AtcmltIiB4MT0iNjgiIHkxPSI0NCIgeDI9IjQ0NCIgeTI9IjQ2OCIgZ3JhZGllbnRVbml0cz0idXNlclNwYWNlT25Vc2UiPiA8c3RvcCBvZmZzZXQ9IjAlIiBzdG9wLWNvbG9yPSIjZmZmZmZmIiBzdG9wLW9wYWNpdHk9IjAuMzQiLz4gPHN0b3Agb2Zmc2V0PSI1MCUiIHN0b3AtY29sb3I9IiNmZmZmZmYiIHN0b3Atb3BhY2l0eT0iMC4wNiIvPiA8c3RvcCBvZmZzZXQ9IjEwMCUiIHN0b3AtY29sb3I9IiMwMDAwMDAiIHN0b3Atb3BhY2l0eT0iMC4yNCIvPiA8L2xpbmVhckdyYWRpZW50PiA8L2RlZnM+IDxwYXRoIGQ9Ik0xMTYgNDQgSDMyMiBDMzM2IDQ0IDM0OSA1MCAzNTkgNjAgTDQyOCAxMjkgQzQzOCAxMzkgNDQ0IDE1MiA0NDQgMTY2IFY0MjAgQzQ0NCA0NDYuNSA0MjIuNSA0NjggMzk2IDQ2OCBIMTE2IEM4OS41IDQ2OCA2OCA0NDYuNSA2OCA0MjAgVjkyIEM2OCA2NS41IDg5LjUgNDQgMTE2IDQ0IFoiIGZpbGw9InVybCgjb3AtYmcpIi8+IDxwYXRoIGQ9Ik0xMTYgNTAgSDMyMiBDMzM0IDUwIDM0NiA1NSAzNTUgNjQgTDQyNCAxMzMgQzQzMyAxNDIgNDM4IDE1NCA0MzggMTY2IFY0MjAgQzQzOCA0NDMuMiA0MTkuMiA0NjIgMzk2IDQ2MiBIMTE2IEM5Mi44IDQ2MiA3NCA0NDMuMiA3NCA0MjAgVjkyIEM3NCA2OC44IDkyLjggNTAgMTE2IDUwIFoiIHN0cm9rZT0idXJsKCNvcC1yaW0pIiBzdHJva2Utd2lkdGg9IjYiLz4gPHJlY3QgeD0iMTc2IiB5PSI0MjQiIHdpZHRoPSIxNjAiIGhlaWdodD0iMTQiIHJ4PSI3IiBmaWxsPSIjZmZmZmZmIiBmaWxsLW9wYWNpdHk9IjAuMjIiLz4gPHBhdGggZD0iTTMzNi42IDI4NCBBOTIgOTIgMCAxIDEgMjMwIDE3Ny40IiBzdHJva2U9IiNmZmZmZmYiIHN0cm9rZS13aWR0aD0iMzgiIHN0cm9rZS1saW5lY2FwPSJyb3VuZCIvPiA8Y2lyY2xlIGN4PSIyNDYiIGN5PSIyNjgiIHI9IjMyIiBmaWxsPSIjZmZmZmZmIi8+IDxwYXRoIGQ9Ik0yODMuNCAxODMuOSBBOTIgOTIgMCAwIDEgMzMwLjEgMjMwLjYiIHN0cm9rZT0idXJsKCNvcC1zaWcpIiBzdHJva2Utd2lkdGg9IjM2IiBzdHJva2UtbGluZWNhcD0icm91bmQiLz4gPHBhdGggZD0iTTMwNC44IDE0Mi44IEExMzggMTM4IDAgMCAxIDM3MS4yIDIwOS4yIiBzdHJva2U9InVybCgjb3Atc2lnKSIgc3Ryb2tlLXdpZHRoPSIyOCIgc3Ryb2tlLWxpbmVjYXA9InJvdW5kIi8+IDwvc3ZnPg=="

const pageCSS = `
/* The site's tokens (website/web/src/input.css, Cobalt & Aqua refresh), so the
   page a console sends you to looks like the place it sends you to: a crisp titanium shell, white
   tiles, deep slate ink, cobalt for links and primary actions, and an aqua selection cursor that
   appears only on hover, focus and the selected thing. Light and dark follow the reader's system
   setting: this opens on a phone in daylight as often as on a television at night. */
:root{color-scheme:light dark;--paper:#f1f4f8;--paper-2:#e7ecf3;--raised:#ffffff;--sunk:#dde4ee;--ink:#0f172a;--ink-2:#334155;--muted:#5b697d;--faint:#8c99ad;
--line:#dce3ed;--line-2:#c2ccdb;--cursor:#0891b2;--cursor-2:#22d3ee;
--accent:#1d4ed8;--accent-2:#2563eb;--accent-weak:#e8f0fe;--accent-line:#bfd4fc;--on-accent:#fff;
--ok:#0d8a4b;--ok-weak:#e3f7ec;--ok-line:#a7e3c3;--bad:#dc2626;--bad-weak:#feecec;--bad-line:#f7bcbc;
--warn:#b45309;--warn-weak:#fef5e1;--warn-line:#f5d694;
--shadow-sm:0 1px 2px rgba(15,23,42,.05);--shadow:0 1px 2px rgba(15,23,42,.05),0 8px 20px -10px rgba(15,23,42,.18);--r:14px}
@media (prefers-color-scheme:dark){:root{--paper:#0f141d;--paper-2:#151c28;--raised:#1a2232;--sunk:#0a0e15;--ink:#f1f5f9;--ink-2:#cbd5e1;--muted:#8b9bb2;--faint:#5f6f86;
--line:#243044;--line-2:#33435d;--cursor:#22d3ee;--cursor-2:#7ef2ff;
--accent:#60a5fa;--accent-2:#93c5fd;--accent-weak:#142544;--accent-line:#25467d;--on-accent:#081226;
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
.brand img{width:28px;height:28px}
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
