package main

const indexHTML = `<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>NanoKVM Two-Way Audio</title>
<style>
 body{font-family:system-ui,sans-serif;background:#0f1115;color:#e6e6e6;text-align:center;padding:2.2em 1em;margin:0}
 h2{font-weight:600;margin-bottom:.2em}
 p.sub{color:#9aa;margin-top:0}
 .row{max-width:440px;margin:.5em auto;text-align:left}
 label{display:block;font-size:.85em;color:#9aa;margin:.6em 0 .2em}
 select{width:100%;padding:.5em;border-radius:8px;border:1px solid #333;background:#1a1d24;color:#eee;font-size:.95em}
 .btns{margin:1.1em 0}
 button{font-size:1.05em;padding:.7em 1.5em;margin:.3em;border-radius:10px;border:0;cursor:pointer;color:#fff}
 #startBtn{background:#1f9d57}#stopBtn{background:#b23b3b}#refreshBtn{background:#3a4150}
 button:disabled{opacity:.4;cursor:default}
 #status{margin-top:.8em;min-height:1.4em;color:#8fd0a8}
 .bar{height:14px;background:#222;border-radius:7px;overflow:hidden;max-width:440px;margin:.5em auto}
 .bar>i{display:block;height:100%;width:0;background:#3aa0e0;transition:width .05s}
 small{color:#888;display:block;margin-top:1.4em;line-height:1.5}
</style>
</head>
<body>
<h2>NanoKVM Two-Way Audio</h2>
<p class="sub">Hear the target machine and talk to it through the NanoKVM.</p>

<div class="row">
 <label for="micSel">Microphone (your voice &rarr; target)</label>
 <select id="micSel"></select>
 <label for="outSel">Output (target audio &rarr; you)</label>
 <select id="outSel"></select>
</div>

<div class="btns">
 <button id="startBtn">Start audio</button>
 <button id="stopBtn" disabled>Stop</button>
 <button id="refreshBtn">Refresh devices</button>
</div>

<div id="status">idle</div>
<div style="color:#9aa;font-size:.85em">mic level</div>
<div class="bar"><i id="lvl"></i></div>

<small>
 On the TARGET PC set its sound OUTPUT and INPUT (mic) to the "USB Audio Device".<br>
 Output device switching needs Chrome/Edge/Brave 110+.
</small>

<script>
var SR=48000;
var ws=null, ac=null, playNode=null, micNode=null, micGain=null, micSrc=null, micStream=null, running=false;
var RING=SR*2, ring=new Float32Array(RING), wpos=0, rpos=0, count=0;
var MAXLAT=Math.floor(SR*0.18);
var micSel=document.getElementById("micSel");
var outSel=document.getElementById("outSel");

function setStatus(t){ document.getElementById("status").textContent=t; }

function fillSelect(sel, list, fallback){
 var cur=sel.value;
 sel.innerHTML="";
 if(!list.length){ var o=document.createElement("option"); o.value=""; o.textContent="(default)"; sel.appendChild(o); return; }
 list.forEach(function(d,i){
  var o=document.createElement("option");
  o.value=d.deviceId;
  o.textContent=d.label || (fallback+" "+(i+1));
  sel.appendChild(o);
 });
 if(cur){ sel.value=cur; }
}

async function listDevices(){
 try{
  var devs=await navigator.mediaDevices.enumerateDevices();
  fillSelect(micSel, devs.filter(function(d){return d.kind==="audioinput";}), "Microphone");
  fillSelect(outSel, devs.filter(function(d){return d.kind==="audiooutput";}), "Output");
 }catch(e){ setStatus("device list error: "+e); }
}

function s16leToF32(ab){ var dv=new DataView(ab); var n=ab.byteLength/2; var f=new Float32Array(n); for(var i=0;i<n;i++){ f[i]=dv.getInt16(i*2,true)/32768; } return f; }
function f32ToS16le(f){ var ab=new ArrayBuffer(f.length*2); var dv=new DataView(ab); for(var i=0;i<f.length;i++){ var s=Math.max(-1,Math.min(1,f[i])); dv.setInt16(i*2, s<0?s*32768:s*32767, true); } return ab; }

function ringWrite(arr){
 for(var i=0;i<arr.length;i++){ ring[wpos]=arr[i]; wpos=(wpos+1)%RING; if(count<RING){count++;} else {rpos=(rpos+1)%RING;} }
 if(count>MAXLAT){ var drop=count-MAXLAT; rpos=(rpos+drop)%RING; count-=drop; }
}

async function applyOutput(){
 if(ac && typeof ac.setSinkId==="function" && outSel.value){
  try{ await ac.setSinkId(outSel.value); }
  catch(e){ setStatus("could not set output device: "+e); }
 }
}

function micConstraints(){
 var a={echoCancellation:true,noiseSuppression:true,autoGainControl:true};
 if(micSel.value){ a.deviceId={exact:micSel.value}; }
 return {audio:a, video:false};
}

async function switchMic(){
 if(!running||!ac) return;
 try{
  var ns=await navigator.mediaDevices.getUserMedia(micConstraints());
  if(micSrc) micSrc.disconnect();
  if(micStream) micStream.getTracks().forEach(function(t){t.stop();});
  micStream=ns;
  micSrc=ac.createMediaStreamSource(micStream);
  micSrc.connect(micNode);
  setStatus("switched microphone");
 }catch(e){ setStatus("mic switch failed: "+e); }
}

async function start(){
 if(running) return;
 try{
  ac=new (window.AudioContext||window.webkitAudioContext)({sampleRate:SR});
  await ac.resume();
  if(Math.abs(ac.sampleRate-SR)>1){ setStatus("note: browser audio is "+ac.sampleRate+"Hz, expected 48000 (audio may be off-pitch)"); }

  var proto=(location.protocol==="https:")?"wss://":"ws://";
  ws=new WebSocket(proto+location.host+"/ws");
  ws.binaryType="arraybuffer";
  ws.onopen=function(){ setStatus("connected — hearing target + mic live"); };
  ws.onclose=function(){ setStatus("disconnected"); stop(); };
  ws.onerror=function(){ setStatus("websocket error"); };
  ws.onmessage=function(ev){ if(ev.data && ev.data.byteLength){ ringWrite(s16leToF32(ev.data)); } };

  playNode=ac.createScriptProcessor(2048,0,1);
  playNode.onaudioprocess=function(e){
   var out=e.outputBuffer.getChannelData(0);
   for(var i=0;i<out.length;i++){
    if(count>=1){ out[i]=ring[rpos]; rpos=(rpos+1)%RING; count-=1; }
    else { out[i]=0; }
   }
  };
  playNode.connect(ac.destination);
  await applyOutput();

  try{
   micStream=await navigator.mediaDevices.getUserMedia(micConstraints());
   await listDevices(); // labels available now that permission is granted
   micSrc=ac.createMediaStreamSource(micStream);
   micNode=ac.createScriptProcessor(1024,1,1);
   var lvl=document.getElementById("lvl");
   micNode.onaudioprocess=function(e){
    var inp=e.inputBuffer.getChannelData(0);
    var peak=0;
    for(var i=0;i<inp.length;i++){ var v=inp[i]; if(v>peak)peak=v; else if(-v>peak)peak=-v; }
    lvl.style.width=Math.min(100,peak*140).toFixed(0)+"%";
    if(ws && ws.readyState===1){ ws.send(f32ToS16le(inp)); }
   };
   micSrc.connect(micNode);
   micGain=ac.createGain(); micGain.gain.value=0;
   micNode.connect(micGain); micGain.connect(ac.destination);
  }catch(err){ setStatus("mic blocked: "+err+" (you can still hear the target)"); }

  running=true;
  document.getElementById("startBtn").disabled=true;
  document.getElementById("stopBtn").disabled=false;
 }catch(err){ setStatus("error: "+err); }
}

function stop(){
 running=false;
 try{ if(ws){ws.onclose=null;ws.close();} }catch(e){}
 try{ if(micStream){ micStream.getTracks().forEach(function(t){t.stop();}); } }catch(e){}
 try{ if(micSrc)micSrc.disconnect(); if(micNode)micNode.disconnect(); if(micGain)micGain.disconnect(); if(playNode)playNode.disconnect(); }catch(e){}
 try{ if(ac)ac.close(); }catch(e){}
 ws=null;ac=null;playNode=null;micNode=null;micSrc=null;micStream=null;
 count=0;rpos=0;wpos=0;
 document.getElementById("startBtn").disabled=false;
 document.getElementById("stopBtn").disabled=true;
 document.getElementById("lvl").style.width="0%";
 if(document.getElementById("status").textContent.indexOf("disconnected")<0) setStatus("stopped");
}

document.getElementById("startBtn").onclick=start;
document.getElementById("stopBtn").onclick=stop;
document.getElementById("refreshBtn").onclick=listDevices;
micSel.onchange=switchMic;
outSel.onchange=applyOutput;
if(navigator.mediaDevices){ navigator.mediaDevices.ondevicechange=listDevices; listDevices(); }
</script>
</body>
</html>`
