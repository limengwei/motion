(() => {
  const scene=document.querySelector('#scene');
  const canvas=document.querySelector('#art');
  const ctx=canvas.getContext('2d');
  const W=canvas.width=Number(scene.dataset.width);
  const H=canvas.height=Number(scene.dataset.height);
  const unit=Math.min(W,H)/1080;
  const w=W/unit,h=H/unit;
  const query=new URLSearchParams(location.search);
  const s={...settings};
  if(query.has('text'))s.text=query.get('text');
  if(/^#[0-9a-f]{6}$/i.test(query.get('color')||''))s.color=query.get('color');
  const clock={p:0};
  const ease=v=>1-Math.pow(1-Math.max(0,Math.min(1,v)),3);
  const avatar=new Image();
  if(s.image) avatar.src=s.image;
  function label(text,x,y,size,color,weight=500) {
    ctx.fillStyle=color;ctx.font=weight+' '+size+'px MotionPuHui,"Segoe UI","Microsoft YaHei",sans-serif';ctx.fillText(text,x,y);
  }
  function panel(x,y,width,height,radius,color) {
    ctx.beginPath();ctx.roundRect(x,y,width,height,radius);ctx.fillStyle=color;ctx.fill();
  }
  function counter(p) {
    const progress=ease(p/.82), cx=w/2-350, cy=h/2-160;
    ctx.globalAlpha=ease(p*12);
    panel(cx,cy,700,320,22,'#101d2b');
    label(s.text,cx+50,cy+68,32,s.color);
    label(Math.round(s.value*progress).toLocaleString('en-US'),cx+45,cy+202,130,'#f2f6ff',650);
    for(let i=0;i<44;i++) panel(cx+50+i*14,cy+248,8,22,3,i/44<progress?s.color:'#294052');
  }
  function lowerThird(p) {
    const enter=ease(p*6), leave=ease((1-p)*8);
    ctx.globalAlpha=enter*leave;
    const x=w*.075-(1-enter)*170,y=h*.77+(1-leave)*64;
    panel(x,y,Math.min(840,w*.85),196,12,'#16212d');
    panel(x,y,12,196,6,s.color);
    ctx.save();ctx.beginPath();ctx.arc(x+114,y+98,62,0,2*Math.PI);ctx.clip();
    ctx.fillStyle=s.color;ctx.fillRect(x+50,y+34,128,128);
    if(avatar.complete && avatar.naturalWidth) {
      const side=Math.min(avatar.width,avatar.height);ctx.drawImage(avatar,(avatar.width-side)/2,(avatar.height-side)/2,side,side,x+52,y+36,124,124);
    } else label((s.text.trim()||'M')[0],x+80,y+120,60,'#142333',700);
    ctx.restore();label(s.text,x+205,y+92,60,'#ffffff',700);label(s.subtitle,x+207,y+148,31,s.color);
  }
  function shutters(p) {
    const t=p<.43?ease(p/.43):p<.57?1:1-ease((p-.57)/.43);
    for(const direction of [-1,1]) {
      ctx.save();ctx.translate(direction*(1-t)*(w*.62+h*.15),0);
      ctx.beginPath();ctx.moveTo(direction<0?0:w,0);ctx.lineTo(w*.5+h*.1-direction*2,0);
      ctx.lineTo(w*.5-h*.1-direction*2,h);ctx.lineTo(direction<0?0:w,h);ctx.closePath();
      ctx.fillStyle=direction<0?s.color:'#5c63d9';ctx.fill();ctx.restore();
    }
  }
  function draw() {
    ctx.setTransform(unit,0,0,unit,0,0);ctx.clearRect(0,0,w,h);ctx.save();
    if(s.id==='data.counter') counter(clock.p);
    if(s.id==='packaging.lower-third') lowerThird(clock.p);
    if(s.id==='transition.shutters') shutters(clock.p);
    ctx.restore();
  }
  const tl=gsap.timeline({paused:true}).to(clock,{p:1,duration:s.duration,ease:'none',onUpdate:draw},0);
  window.__timelines=window.__timelines||{};window.__timelines.motion=tl;
  draw();avatar.onload=draw;
  Promise.all([document.fonts.load('400 32px MotionPuHui'),document.fonts.load('600 60px MotionPuHui')]).then(draw);
  if(query.has('poster'))tl.progress(.48);
  if(query.has('play')) tl.repeat(-1).play();
})();
