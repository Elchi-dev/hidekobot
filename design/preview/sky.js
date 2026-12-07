/* HidekoBot: the painted night sky, shooting stars, fireflies and the frame. Shared by every page. */
{
const RM = matchMedia('(prefers-reduced-motion: reduce)').matches;
const root = document.documentElement;
const $ = s => document.querySelector(s);
/* The sky runs on the wall clock, so it looks the same on every page and the scene carries over. */
const clock = () => (Date.now() / 1000) % 20000;
let mx = 0, my = 0, tx = 0, ty = 0;
addEventListener('pointermove', e => { tx = e.clientX / innerWidth * 2 - 1; ty = e.clientY / innerHeight * 2 - 1 }, { passive: true });

/* ---------- frame (the opening screen becomes a frame, as on samkra.org) ---------- */
const hero = $('[data-hero]'), bar = $('.bar');
let p = -1;
const onScroll = () => {
  let next = 1;
  if (hero) { const h = hero.offsetHeight || 1; next = Math.min(1, Math.max(0, (scrollY - h * .35) / (h * .4))) }
  next = Math.round(next * 1000) / 1000;
  if (next === p) return; p = next;
  root.style.setProperty('--p', p);
  const on = p > .6;
  if (bar && bar.classList.contains('on') !== on) { bar.classList.toggle('on', on); bar.querySelectorAll('a,button').forEach(a => a.tabIndex = on ? 0 : -1) }
};
addEventListener('scroll', onScroll, { passive: true }); onScroll();

/* ---------- sky ---------- */
const cv = $('#sky'), gl = cv && cv.getContext('webgl2', { antialias: false, alpha: false, preserveDrawingBuffer: false });
const moonAt = () => innerWidth / innerHeight < .8 ? [.78, .86] : [.77, .78];
let drawSky = null;
if (!gl) root.classList.add('nogl'); else {
const VS=`#version 300 es
in vec2 a;void main(){gl_Position=vec4(a,0,1);}`;
const COMMON=`#version 300 es
precision highp float;
float h(vec2 p){p=fract(p*vec2(123.34,456.21));p+=dot(p,p+45.32);return fract(p.x*p.y);}
float n(vec2 p){vec2 i=floor(p),f=fract(p);f=f*f*(3.-2.*f);return mix(mix(h(i),h(i+vec2(1,0)),f.x),mix(h(i+vec2(0,1)),h(i+1.),f.x),f.y);}
float fbm(vec2 p){float s=0.,a=.5;for(int i=0;i<5;i++){s+=a*n(p);p=mat2(1.6,1.2,-1.2,1.6)*p;a*=.5;}return s;}
`;
const PAINT=COMMON+`
uniform vec2 R;uniform float T;uniform vec2 M;uniform vec2 MO;out vec4 o;
float fb3(vec2 p){float s=0.,a=.5;for(int i=0;i<3;i++){s+=a*n(p);p=mat2(1.6,1.2,-1.2,1.6)*p;a*=.5;}return s/.875;}
vec3 sky(float y){
 vec3 c=mix(vec3(1.,.62,.46),vec3(.62,.36,.58),smoothstep(.0,.12,y));
 c=mix(c,vec3(.20,.27,.66),smoothstep(.08,.34,y));
 c=mix(c,vec3(.09,.11,.36),smoothstep(.32,.7,y));
 return mix(c,vec3(.04,.035,.13),smoothstep(.66,1.08,y));}
float puffs(float x,float sc,float sd,float rm){
 float xs=x*sc,i0=floor(xs),t=-1.;
 for(int k=-1;k<=1;k++){float i=i0+float(k),hh=h(vec2(i,sd));
  float cx=i+.5+(h(vec2(i,sd+1.))-.5)*.7,r=rm*(.5+.5*hh)*step(.22,hh),dx=xs-cx;
  if(abs(dx)<r)t=max(t,sqrt(r*r-dx*dx));}
 return t<0.?-1.:t/sc;}
float topAt(float x,float c,float sd,float amp){
 float big=puffs(x,2.2,sd,.62),md=puffs(x,5.,sd+9.,.8),sm=puffs(x,11.,sd+4.,.9);
 float t=big>0.?big+max(md,0.)*.55+max(sm,0.)*.3:(md>0.?md*.7+max(sm,0.)*.3:-1.);
 return t<0.?-1.:amp*t;}
vec4 bank(vec2 p,float y,float c,float sp,float sd,float amp,float dir){
 float sc=clamp(R.x/R.y/1.5,.45,1.);amp*=sc;
 float x=p.x/sc+T*sp+sd;x+=(fb3(vec2(x*7.,sd))-.5)*.06;
 float ht=topAt(x,c,sd,amp);ht+=ht>0.?(fbm(vec2(x*26.,sd+3.))-.5)*.022*amp:0.;float tp=c+ht;
 float sl=topAt(x+.01,c,sd,amp)-topAt(x-.01,c,sd,amp);
 float bt=c-.022*smoothstep(0.,.035,ht)+.005*n(vec2(x*3.,sd+5.));
 float pe=(fbm(vec2(x*9.,y*14.)+sd)-.5)*.018;
 float dt=tp-y+pe,db=y-bt+pe*.5;dt+=(n(vec2(x*11.,y*13.)+sd)-.5)*.014;
 float m=smoothstep(0.,.006,dt)*smoothstep(0.,.03,db);
 return vec4(m,dt,db,clamp(-sl*dir*6.,-.4,.8));}
vec3 shadeC(vec4 b,float y,float near,float far){
 float k=.75+.8*near+b.w;
 vec3 sh=vec3(.21,.23,.50),md=vec3(.36,.38,.72),hi=vec3(.66,.66,.92),rm=vec3(1.,.93,.82);
 vec3 cc=mix(sh,md,1.-smoothstep(.083*k,.091*k,b.y));
 cc=mix(cc,hi,1.-smoothstep(.024*k,.032*k,b.y));
 cc=mix(cc,rm,(1.-smoothstep(.006*k,.012*k,b.y))*(.35+.65*near));
 cc=mix(cc,vec3(.86,.52,.58),(1.-smoothstep(.01,.03,b.z))*(1.-smoothstep(.3,.55,y))*.6);
 return mix(cc,mix(vec3(.24,.28,.62),cc,.55),far);}
void main(){
 vec2 uv=gl_FragCoord.xy/R;float ar=R.x/R.y;vec2 p=vec2(uv.x*ar,uv.y)+M*vec2(.025,.015);
 vec3 c=sky(uv.y);
 vec2 mw=p-vec2(.15*ar,1.02);float an=-.55;vec2 r=mat2(cos(an),-sin(an),sin(an),cos(an))*mw;
 float band=exp(-r.y*r.y*18.);
 c+=vec3(.36,.38,.70)*band*smoothstep(.35,.85,fbm(r*vec2(2.,9.)+3.))*.45;
 c-=vec3(.05,.05,.09)*band*smoothstep(.5,.75,fbm(r*vec2(4.,15.)))*.8;
 vec2 mo=vec2(MO.x*ar,MO.y);float dm=length(p-mo);
 c+=vec3(.55,.58,.85)*exp(-dm*3.2)*.28;
 float near=exp(-abs(p.x-mo.x)*1.6)*smoothstep(.0,.3,mo.y-uv.y+.3);
 float dir=sign(mo.x-p.x);
 vec4 b2=bank(p,uv.y,.6,.006,11.,.22,dir);
 c=mix(c,shadeC(b2,uv.y,near,.45),b2.x*.9);
 vec4 b1=bank(p,uv.y,.37,.011,3.,.55,dir);
 c=mix(c,shadeC(b1,uv.y,near,0.),b1.x);
 float m=max(b1.x,b2.x*.9);
 float ci=fbm(vec2(p.x*1.1+T*.006,p.y*7.)+9.);
 float cm=smoothstep(.58,.8,ci)*smoothstep(.62,.82,uv.y)*.28;
 c=mix(c,vec3(.48,.50,.80)+near*.3,cm*(1.-m));
 o=vec4(c,max(m,cm));}`;
const KUWA=`#version 300 es
precision highp float;uniform sampler2D S;uniform vec2 R;out vec4 o;
void main(){vec2 uv=gl_FragCoord.xy/R,px=1./R;
 vec4 m0=vec4(0),m1=vec4(0),m2=vec4(0),m3=vec4(0);vec3 s0=vec3(0),s1=vec3(0),s2=vec3(0),s3=vec3(0);
 for(int j=-3;j<=3;j++)for(int i=-3;i<=3;i++){vec4 c=texture(S,uv+vec2(i,j)*px);vec3 q=c.rgb*c.rgb;
  if(i<=0&&j<=0){m0+=c;s0+=q;} if(i>=0&&j<=0){m1+=c;s1+=q;} if(i<=0&&j>=0){m2+=c;s2+=q;} if(i>=0&&j>=0){m3+=c;s3+=q;}}
 m0/=16.;m1/=16.;m2/=16.;m3/=16.;
 vec3 v0=abs(s0/16.-m0.rgb*m0.rgb),v1=abs(s1/16.-m1.rgb*m1.rgb),v2=abs(s2/16.-m2.rgb*m2.rgb),v3=abs(s3/16.-m3.rgb*m3.rgb);
 float a=v0.r+v0.g+v0.b,b=v1.r+v1.g+v1.b,c=v2.r+v2.g+v2.b,d=v3.r+v3.g+v3.b;
 vec4 r=m0;float best=a; if(b<best){best=b;r=m1;} if(c<best){best=c;r=m2;} if(d<best){r=m3;}
 o=r;}`;
const COMP=COMMON+`
uniform sampler2D S;uniform vec2 R;uniform float T;uniform vec2 M;uniform vec2 MO;out vec4 o;
vec3 star(vec2 p,float sc,float th,float sd,float glint){
 vec2 g=p*sc,id=floor(g),f=fract(g)-.5;float r=h(id+sd);if(r<th)return vec3(0);
 f-=(vec2(h(id+sd+1.),h(id+sd+2.))-.5)*.6;float b=(r-th)/(1.-th);
 float tw=.55+.45*sin(T*(.8+2.5*h(id+sd+3.))+r*50.);
 float d=length(f);float core=1.-smoothstep(0.,.05+.06*b,d);
 float cr=(exp(-abs(f.x)*70.)*exp(-abs(f.y)*7.)+exp(-abs(f.y)*70.)*exp(-abs(f.x)*7.))*glint*b;
 vec3 col=mix(vec3(.75,.82,1.),vec3(1.,.9,.75),h(id+sd+4.));
 return col*(core*1.4+cr*1.1)*tw*(.4+b);}
void main(){
 vec2 uv=gl_FragCoord.xy/R;vec4 pt=texture(S,uv);vec3 c=pt.rgb;
 vec2 p=gl_FragCoord.xy/R.y+M*vec2(.012,.008);
 float vis=(1.-pt.a*.95)*smoothstep(.16,.5,uv.y);
 c+=(star(p,90.,.982,1.,0.)+star(p,34.,.975,7.,1.)+star(p,13.,.965,3.,1.))*vis;
 float ar=R.x/R.y;vec2 mo=vec2(MO.x*ar,MO.y)+M*vec2(.02,.012);vec2 pm=vec2(uv.x*ar,uv.y)+M*vec2(.02,.012);
 float dm=length(pm-mo);float rad=.052;
 float disc=1.-smoothstep(rad-.002,rad+.002,dm);
 vec2 mq=(pm-mo)/rad;float cra=fbm(mq*3.+2.);
 vec3 mc=vec3(1.,.95,.85)-vec3(.13,.12,.06)*smoothstep(.5,.7,cra)-vec3(.05)*smoothstep(.3,1.,length(mq-vec2(-.25,.2)));
 c=mix(c,mc,disc*(1.-pt.a*.7));
 c+=vec3(1.,.9,.78)*(exp(-max(dm-rad,0.)*26.)*.3+exp(-dm*5.)*.1)*(1.-disc)*(1.-pt.a*.5);
 c=mix(vec3(dot(c,vec3(.3,.59,.11))),c,1.1);
 c+=(fract(sin(dot(gl_FragCoord.xy,vec2(12.9898,78.233)))*43758.5453)-.5)*.024;
 c*=1.-.28*smoothstep(.45,1.25,length((uv-.5)*vec2(ar*.6,1.)));
 o=vec4(c,1.);}`;

const sh = (t, s) => { const x = gl.createShader(t); gl.shaderSource(x, s); gl.compileShader(x); if (!gl.getShaderParameter(x, gl.COMPILE_STATUS)) throw new Error(gl.getShaderInfoLog(x)); return x };
const prog = fs => { const p = gl.createProgram(); gl.attachShader(p, sh(gl.VERTEX_SHADER, VS)); gl.attachShader(p, sh(gl.FRAGMENT_SHADER, fs)); gl.bindAttribLocation(p, 0, 'a'); gl.linkProgram(p); if (!gl.getProgramParameter(p, gl.LINK_STATUS)) throw new Error(gl.getProgramInfoLog(p)); const u = {}; return { p, u: n => u[n] ?? (u[n] = gl.getUniformLocation(p, n)) } };
try {
  const P = prog(PAINT), K = prog(KUWA), C = prog(COMP);
  const buf = gl.createBuffer(); gl.bindBuffer(gl.ARRAY_BUFFER, buf); gl.bufferData(gl.ARRAY_BUFFER, new Float32Array([-1, -1, 3, -1, -1, 3]), gl.STATIC_DRAW); gl.enableVertexAttribArray(0); gl.vertexAttribPointer(0, 2, gl.FLOAT, false, 0, 0);
  const mk = () => { const t = gl.createTexture(); gl.bindTexture(gl.TEXTURE_2D, t); for (const [k, v] of [[gl.TEXTURE_MIN_FILTER, gl.LINEAR], [gl.TEXTURE_MAG_FILTER, gl.LINEAR], [gl.TEXTURE_WRAP_S, gl.CLAMP_TO_EDGE], [gl.TEXTURE_WRAP_T, gl.CLAMP_TO_EDGE]]) gl.texParameteri(gl.TEXTURE_2D, k, v); return { t, f: gl.createFramebuffer() } };
  const A = mk(), B = mk(); let W = 1, H = 1, w = 1, hh = 1;
  const size = () => { const d = Math.min(devicePixelRatio || 1, 1.5); W = Math.round(innerWidth * d); H = Math.round(innerHeight * d); cv.width = W; cv.height = H; const s = Math.min(1, 1400 / Math.max(innerWidth, innerHeight)) * Math.min(d, 1); w = Math.max(2, Math.round(innerWidth * s * .9)); hh = Math.max(2, Math.round(innerHeight * s * .9)); for (const x of [A, B]) { gl.bindTexture(gl.TEXTURE_2D, x.t); gl.texImage2D(gl.TEXTURE_2D, 0, gl.RGBA8, w, hh, 0, gl.RGBA, gl.UNSIGNED_BYTE, null); gl.bindFramebuffer(gl.FRAMEBUFFER, x.f); gl.framebufferTexture2D(gl.FRAMEBUFFER, gl.COLOR_ATTACHMENT0, gl.TEXTURE_2D, x.t, 0) } };
  size(); addEventListener('resize', () => { size(); if (RM) drawSky() });
  drawSky = () => { const T = clock(), MO = moonAt();
    gl.bindFramebuffer(gl.FRAMEBUFFER, A.f); gl.viewport(0, 0, w, hh); gl.useProgram(P.p); gl.uniform2f(P.u('R'), w, hh); gl.uniform1f(P.u('T'), T); gl.uniform2f(P.u('M'), mx, -my); gl.uniform2f(P.u('MO'), MO[0], MO[1]); gl.drawArrays(gl.TRIANGLES, 0, 3);
    gl.bindFramebuffer(gl.FRAMEBUFFER, B.f); gl.useProgram(K.p); gl.activeTexture(gl.TEXTURE0); gl.bindTexture(gl.TEXTURE_2D, A.t); gl.uniform1i(K.u('S'), 0); gl.uniform2f(K.u('R'), w, hh); gl.drawArrays(gl.TRIANGLES, 0, 3);
    gl.bindFramebuffer(gl.FRAMEBUFFER, null); gl.viewport(0, 0, W, H); gl.useProgram(C.p); gl.bindTexture(gl.TEXTURE_2D, B.t); gl.uniform1i(C.u('S'), 0); gl.uniform2f(C.u('R'), W, H); gl.uniform1f(C.u('T'), T); gl.uniform2f(C.u('M'), mx, -my); gl.uniform2f(C.u('MO'), MO[0], MO[1]); gl.drawArrays(gl.TRIANGLES, 0, 3) };
} catch (err) { console.error(err); root.classList.add('nogl'); drawSky = null }
}

/* ---------- shooting stars and fireflies ---------- */
const fx = $('#fx'), cx = fx && fx.getContext('2d');
const fsize = () => { if (!fx) return; const d = Math.min(devicePixelRatio || 1, 2); fx.width = innerWidth * d; fx.height = innerHeight * d; cx.setTransform(d, 0, 0, d, 0, 0) };
fsize(); addEventListener('resize', fsize);
const shots = [], flies = Array.from({ length: 14 }, () => ({ x: Math.random(), y: .64 + Math.random() * .26, p: Math.random() * 6.28, s: .3 + Math.random() * .7 }));
const shoot = (x, y) => shots.push({ x: x ?? innerWidth * (.3 + Math.random() * .65), y: y ?? innerHeight * (.04 + Math.random() * .25), vx: -(5 + Math.random() * 4), vy: 2 + Math.random() * 1.6, life: 1 });
let next = performance.now() + 2200;
addEventListener('click', e => { if (e.target.closest('a,button,[data-solid]')) return; for (let i = 0; i < 3; i++) setTimeout(() => shoot(e.clientX + i * 30, e.clientY - i * 20), i * 140) });
const drawFx = now => { if (!cx) return; cx.clearRect(0, 0, innerWidth, innerHeight);
  if (now > next) { shoot(); next = now + 3500 + Math.random() * 5000 }
  for (let i = shots.length - 1; i >= 0; i--) { const s = shots[i]; s.x += s.vx; s.y += s.vy; s.life -= .014; if (s.life <= 0) { shots.splice(i, 1); continue }
    const g = cx.createLinearGradient(s.x, s.y, s.x - s.vx * 16, s.y - s.vy * 16); g.addColorStop(0, `rgba(255,244,220,${s.life})`); g.addColorStop(1, 'rgba(255,244,220,0)');
    cx.strokeStyle = g; cx.lineWidth = 1.8; cx.lineCap = 'round'; cx.beginPath(); cx.moveTo(s.x, s.y); cx.lineTo(s.x - s.vx * 16, s.y - s.vy * 16); cx.stroke() }
  for (const f of flies) { f.p += .01 * f.s; const x = (f.x + Math.sin(f.p * .7) * .03) * innerWidth, y = (f.y + Math.cos(f.p) * .02) * innerHeight, a = (.3 + .35 * Math.sin(f.p * 3)) * (1 - Math.max(p, 0) * .6);
    const g = cx.createRadialGradient(x, y, 0, x, y, 9); g.addColorStop(0, `rgba(255,225,150,${a})`); g.addColorStop(.25, `rgba(255,190,100,${a * .45})`); g.addColorStop(1, 'rgba(255,190,100,0)');
    cx.fillStyle = g; cx.fillRect(x - 9, y - 9, 18, 18) } };

const frame = now => { mx += (tx - mx) * .04; my += (ty - my) * .04; if (drawSky) drawSky(); drawFx(now); requestAnimationFrame(frame) };
if (RM) { if (drawSky) drawSky() } else requestAnimationFrame(frame);

/* ---------- small things every page uses ---------- */
document.querySelectorAll('.kira').forEach(b => {
  b.insertAdjacentHTML('beforeend', '<i class="sp"></i><i class="sp"></i><i class="sp"></i><i class="sp"></i>');
});
const io = new IntersectionObserver(es => es.forEach(e => { if (e.isIntersecting) { e.target.classList.add('in'); io.unobserve(e.target) } }), { threshold: .15 });
document.querySelectorAll('[data-in]').forEach((el, i) => { el.style.setProperty('--i', i % 8); io.observe(el) });
const toast = $('#toast');
document.querySelectorAll('[data-soon]').forEach(b => b.addEventListener('click', e => { e.preventDefault(); if (!toast) return; toast.textContent = b.dataset.soon; toast.classList.add('on'); clearTimeout(toast._h); toast._h = setTimeout(() => toast.classList.remove('on'), 2200) }));
}
