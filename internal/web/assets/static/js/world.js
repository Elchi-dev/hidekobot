/* HidekoBot: the painted world behind every page.
   Sky, clouds, distant trees and light are painted in WebGL2 (paint pass at reduced size, a Kuwahara pass for
   brush strokes, then a composite at full size with stars, sun or moon, the foreground silhouettes and their rim
   light). The foreground (tree, leaves, grass, flowers, fox) is drawn by fg.js into a canvas once per size.
   Theme: 0 is the evening (light), 1 is the night (dark). The sky runs on the wall clock, so it looks the same on
   every page. window.HK.world exposes setTheme(n, ms) and dive(ms) for the theme switch and the panel. */
(() => {
const RM = matchMedia('(prefers-reduced-motion: reduce)').matches;
const root = document.documentElement;
const clock = () => (Date.now() / 1000) % 20000;
const state = { night: root.dataset.theme === 'light' ? 0 : 1, cam: +(root.dataset.cam || 0) };
let markReady;
const world = { state, setTheme: null, dive: null, ready: false, whenReady: new Promise(r => { markReady = r }) };
window.HK = window.HK || {}; window.HK.world = world;

const cv = document.getElementById('sky');
const gl = cv && cv.getContext('webgl2', { antialias: false, alpha: false });
if (!gl) { root.classList.add('nogl'); markReady(null); return }

/* Quality. Without a GPU (blocked driver, hardware acceleration off, or a headless test) WebGL runs in
   software on the CPU and every frame blocks the page for hundreds of milliseconds. There the world paints
   one still and repaints only when something changes. On a GPU that still cannot keep up, the frame times
   decide: first a smaller canvas, then the still. Levels: 0 full, 1 light, 2 still. */
const dbg = gl.getExtension('WEBGL_debug_renderer_info');
const renderer = dbg ? String(gl.getParameter(dbg.UNMASKED_RENDERER_WEBGL)) : '';
let level = /swiftshader|llvmpipe|lavapipe|softpipe|software|basic render|\bwarp\b/i.test(renderer) ? 2 : 0;
const LEVELS = ['full', 'light', 'still'];
root.dataset.world = LEVELS[level];

const VS = `#version 300 es
in vec2 a;void main(){gl_Position=vec4(a,0,1);}`;
const COMMON = `#version 300 es
precision highp float;
float h(vec2 p){p=fract(p*vec2(123.34,456.21));p+=dot(p,p+45.32);return fract(p.x*p.y);}
float n(vec2 p){vec2 i=floor(p),f=fract(p);f=f*f*(3.-2.*f);return mix(mix(h(i),h(i+vec2(1,0)),f.x),mix(h(i+vec2(0,1)),h(i+1.),f.x),f.y);}
float fbm(vec2 p){float s=0.,a=.5;for(int i=0;i<5;i++){s+=a*n(p);p=mat2(1.6,1.2,-1.2,1.6)*p;a*=.5;}return s;}
float fb3(vec2 p){float s=0.,a=.5;for(int i=0;i<3;i++){s+=a*n(p);p=mat2(1.6,1.2,-1.2,1.6)*p;a*=.5;}return s/.875;}
uniform vec2 R;uniform float T;uniform float NI;uniform float CAM;uniform vec2 SUN;uniform vec2 MOON;
vec3 skyE(float y){
 vec3 c=vec3(1.,.95,.78);
 c=mix(c,vec3(1.,.80,.50),smoothstep(.17,.25,y));
 c=mix(c,vec3(.97,.62,.52),smoothstep(.23,.34,y));
 c=mix(c,vec3(.86,.52,.64),smoothstep(.32,.45,y));
 c=mix(c,vec3(.58,.42,.68),smoothstep(.43,.6,y));
 c=mix(c,vec3(.33,.29,.60),smoothstep(.58,.76,y));
 c=mix(c,vec3(.19,.19,.46),smoothstep(.74,.92,y));
 return mix(c,vec3(.13,.14,.36),smoothstep(.9,1.1,y));}
vec3 skyN(float y){
 vec3 c=vec3(.44,.33,.58);
 c=mix(c,vec3(.30,.26,.54),smoothstep(.17,.28,y));
 c=mix(c,vec3(.17,.17,.42),smoothstep(.26,.5,y));
 c=mix(c,vec3(.08,.09,.25),smoothstep(.48,.8,y));
 return mix(c,vec3(.035,.045,.15),smoothstep(.78,1.1,y));}
vec3 sky(float y){return mix(skyE(y),skyN(y),NI);}
float farHill(float x){return .192+.012*sin(x*2.3+1.)+.008*sin(x*5.1+2.)+.004*sin(x*13.+.3);}
float trees(float x){
 float base=.152+.008*sin(x*1.7+.4);
 float t=-1.;
 for(int s=0;s<2;s++){
  float sc=s==0?34.:70.,xs=x*sc,i0=floor(xs);
  for(int k=-1;k<=1;k++){float i=i0+float(k),hh=h(vec2(i,float(s)*7.+1.));
   float r=(.42+.5*hh)*(s==0?1.:.7),cx=i+.5+(h(vec2(i,float(s)+3.))-.5)*.5,dx=xs-cx;
   if(abs(dx)<r)t=max(t,(sqrt(r*r-dx*dx)+(s==0?.25:.0)*hh)/sc);}}
 return base+max(t,0.)*.9+.0035*(fbm(vec2(x*140.,2.))-.5);}
`;
// The noise fields (cloud density, horizon streaks, the Milky Way) are computed once per pixel in their own
// pass; the paint pass only looks them up. Seven cloud lookups used to be seven full fbm evaluations, which
// took Windows drivers seconds to compile.
const DENS = COMMON + `out vec4 o;
float cloudD(vec2 p){
 float d=fbm(vec2(p.x*3.4+T*.004,p.y*11.))*.9+fbm(vec2(p.x*9.-T*.002,p.y*24.))*.3;
 float band=smoothstep(.32,.44,p.y)*(1.-smoothstep(.7,.84,p.y));
 return d*(.35+.75*band);}
void main(){
 vec2 uv=gl_FragCoord.xy/R;float ar=R.x/R.y;
 float y=uv.y-CAM;vec2 p=vec2(uv.x*ar,y);
 float d=clamp(cloudD(p)/1.6,0.,.9999)*255.;
 float sk=fbm(vec2(p.x*.9+T*.003,y*46.+fbm(vec2(p.x*2.,y*6.))*3.));
 float st=smoothstep(.62,.74,sk)*smoothstep(.2,.6,fbm(vec2(p.x*1.4,3.3)));
 vec2 mw=p-vec2(.2*ar,1.05);float an=-.5;vec2 r=mat2(cos(an),-sin(an),sin(an),cos(an))*mw;
 o=vec4(floor(d)/255.,fract(d),st,fbm(r*vec2(2.,9.)+3.));}`;
const PAINT = COMMON + `uniform sampler2D D;out vec4 o;
float cloudD(vec2 p){vec4 t=texture(D,vec2(p.x*R.y/R.x,p.y+CAM));return (t.r*255.+t.g)/255.*1.6;}
void main(){
 vec2 uv=gl_FragCoord.xy/R;float ar=R.x/R.y;
 float y=uv.y-CAM;vec2 p=vec2(uv.x*ar,y);
 vec3 c=sky(y);
 vec2 sun=vec2(SUN.x*ar,SUN.y),moon=vec2(MOON.x*ar,MOON.y);
 float ds=length((p-sun)*vec2(1.,1.25)),dm=length(p-moon);
 c+=vec3(1.,.82,.52)*(exp(-ds*2.6)*.42+exp(-ds*9.)*.4)*(1.-NI);
 c+=vec3(.58,.6,.9)*exp(-dm*3.)*.25*NI;
 // milky way, only at night
 vec2 mw=p-vec2(.2*ar,1.05);float an=-.5;vec2 r=mat2(cos(an),-sin(an),sin(an),cos(an))*mw;
 float band=exp(-r.y*r.y*16.);
 c+=vec3(.38,.38,.72)*band*smoothstep(.4,.85,texture(D,uv).a)*.28*NI;
 // clouds: flat fragments lit from below by the sun, from above by the moon
 float th=.64;
 float d=cloudD(p);
 float m=smoothstep(th,th+.035,d);
 float below=(smoothstep(th,th+.06,cloudD(p-vec2(0,.006)))+smoothstep(th,th+.06,cloudD(p-vec2(0,.015)))+smoothstep(th,th+.06,cloudD(p-vec2(0,.026))))/3.;
 float above=.5*(smoothstep(th,th+.06,cloudD(p+vec2(0,.008)))+smoothstep(th,th+.06,cloudD(p+vec2(0,.024))));
 float deep=smoothstep(th+.04,th+.22,d);
 vec2 toL=normalize(mix(sun,moon,NI)-p);
 float sideL=smoothstep(th,th+.05,cloudD(p+toL*.02));
 float lowE=(1.-below), topE=(1.-above), litE=(1.-sideL);
 float near=exp(-ds*1.6);
 vec3 body=mix(vec3(.60,.40,.64),vec3(.36,.28,.58),smoothstep(.45,.8,y));
 body=mix(body,vec3(.70,.46,.64),near*.6);
 vec3 glow=mix(vec3(.98,.58,.62),vec3(1.,.80,.50),near);
 vec3 ce=mix(body,body*.85,deep);
 ce=mix(ce,glow,clamp(lowE*(.4+.5*near)+litE*near*.5,0.,1.)*.85);
 ce=mix(ce,vec3(1.,.94,.78),clamp(lowE*litE*near,0.,1.)*.55);
 vec3 bodyN=mix(vec3(.17,.17,.38),vec3(.10,.11,.28),smoothstep(.45,.85,y));
 vec3 cn=mix(bodyN,bodyN*.82,deep);
 float nearM=exp(-dm*2.);
 cn=mix(cn,vec3(.42,.44,.74),clamp(topE*(.35+.55*nearM),0.,1.)*.8);
 cn=mix(cn,vec3(.9,.9,1.),clamp(topE*litE*nearM,0.,1.)*.45);
 c=mix(c,mix(ce,cn,NI),m*mix(1.,.9,NI));
 // thin golden streaks near the horizon
 float st=texture(D,uv).b*smoothstep(.19,.26,y)*(1.-smoothstep(.28,.37,y));
 vec3 stc=mix(vec3(1.,.66,.58),vec3(1.,.9,.66),exp(-ds*2.));
 c=mix(c,mix(stc,vec3(.3,.28,.52),NI),st*.85);
 // distant land: soft hills in haze, then a tree line of round crowns
 float fh=farHill(p.x),tl=trees(p.x);
 vec3 hazeC=sky(.2);
 vec3 fhc=mix(mix(vec3(.62,.44,.64),hazeC,.45),mix(vec3(.22,.2,.42),hazeC,.35),NI);
 fhc+=vec3(1.,.8,.55)*exp(-ds*3.)*.35*(1.-NI);
 float mf=smoothstep(.0,.002,fh-y);
 c=mix(c,fhc,mf);
 vec3 tc=mix(vec3(.29,.21,.45),vec3(.11,.1,.27),NI);
 float tlit=1.-smoothstep(0.,.008,tl-y);
 tc=mix(tc,mix(vec3(1.,.72,.55),vec3(.45,.45,.75),NI),tlit*mix(exp(-ds*2.2)*.9,exp(-dm*1.5)*.5,NI));
 tc=mix(tc,tc*.8,smoothstep(.0,.06,tl-y));
 float mt=smoothstep(.0,.0025,tl-y);
 c=mix(c,tc,mt);
 // ground below the tree line, and earth when the camera dives
 vec3 earth=mix(vec3(.957,.937,.906),vec3(.043,.051,.11),NI);
 c=mix(c,mix(mix(vec3(.13,.1,.27),vec3(.05,.05,.13),NI),earth,smoothstep(0.,-.25,y)),smoothstep(.13,.07,y));
 o=vec4(c,max(max(m,mf),mt));}`;
const KUWA = `#version 300 es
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
const COMP = COMMON + `uniform sampler2D S;uniform sampler2D FG;out vec4 o;
vec4 star(vec2 p,float sc,float th,float sd,float glint){
 vec2 g=p*sc,id=floor(g),f=fract(g)-.5;float r=h(id+sd);if(r<th)return vec4(0);
 f-=(vec2(h(id+sd+1.),h(id+sd+2.))-.5)*.6;float b=(r-th)/(1.-th);
 float tw=.55+.45*sin(T*(.7+2.4*h(id+sd+3.))+r*50.);
 float d=length(f);
 float core=1.-smoothstep(0.,.045+.05*b,d);
 float halo=exp(-d*d*60.)*.35;
 float cr=(exp(-abs(f.x)*70.)*exp(-abs(f.y)*7.)+exp(-abs(f.y)*70.)*exp(-abs(f.x)*7.))*glint*b;
 vec3 col=mix(vec3(.8,.85,1.),vec3(1.,.92,.8),h(id+sd+4.));
 return vec4(col*(core*1.3+halo+cr),1.);}
void main(){
 vec2 uv=gl_FragCoord.xy/R;float ar=R.x/R.y;float y=uv.y-CAM;
 vec4 pt=texture(S,uv);vec3 c=pt.rgb;
 vec2 p=vec2(uv.x*ar,y);
 vec2 sun=vec2(SUN.x*ar,SUN.y),moon=vec2(MOON.x*ar,MOON.y);
 float ds=length((p-sun)*vec2(1.,1.25)),dm=length(p-moon);
 // stars: few and soft in the evening, many at night; some as large soft bokeh
 float vis=(1.-pt.a)*smoothstep(.36,.62,y)*mix(.85*smoothstep(.25,.9,ds),1.,NI);
 vec2 sp=gl_FragCoord.xy/R.y+vec2(0,-CAM);
 c+=(star(sp,95.,.978,1.,0.).rgb+star(sp,38.,.972,7.,1.).rgb+star(sp,14.,.962,3.,1.).rgb)*vis;
 vec2 bg=sp*7.;vec2 bid=floor(bg);vec2 bf=fract(bg)-.5;float br=h(bid+21.);
 if(br>.9){bf-=(vec2(h(bid+22.),h(bid+23.))-.5)*.5;float bd=length(bf);c+=vec3(1.,.93,.85)*(1.-smoothstep(.06,.13,bd))*.07*(.6+.4*sin(T*.6+br*30.))*vis;}
 // the sun on the horizon, the moon high at night
 float rs=.03,ins=1.-smoothstep(rs-.002,rs+.002,ds);
 c=mix(c,vec3(1.,.98,.9),ins*(1.-pt.a)*(1.-NI));
 c+=vec3(1.,.86,.6)*(exp(-max(ds-rs,0.)*18.)*.5+exp(-ds*4.)*.18)*(1.-NI);
 float rm=.042,inm=1.-smoothstep(rm-.002,rm+.002,dm);
 vec2 mq=(p-moon)/rm;float cra=fbm(mq*3.+2.);
 vec3 mc=vec3(1.,.96,.88)-vec3(.13,.12,.07)*smoothstep(.5,.7,cra);
 c=mix(c,mc,inm*(1.-pt.a*.7)*NI);
 c+=vec3(.9,.9,1.)*(exp(-max(dm-rm,0.)*24.)*.28+exp(-dm*5.)*.08)*(1.-inm)*NI;
 // foreground silhouettes with light from the sun or moon on their edges
 vec2 fu=vec2(uv.x,1.-y);
 float sway=(1.-smoothstep(.0,.35,y))*sin(T*1.1+uv.x*9.+sin(T*.7+uv.x*3.))*.0016;
 vec2 fw=fu+vec2(sway*(1.-fu.y)*3.,0.);
 vec4 fg=y>0.?texture(FG,fw):vec4(0,0,0,0);
 if(y>0.&&fg.a>.001){
  float b1=textureLod(FG,fw,2.5).a,b2=textureLod(FG,fw,4.).a;
  vec2 e=vec2(2.5/R.x,2.5/R.y);
  vec2 gr=vec2(textureLod(FG,fw+vec2(e.x,0),2.5).a-textureLod(FG,fw-vec2(e.x,0),2.5).a,textureLod(FG,fw-vec2(0,e.y),2.5).a-textureLod(FG,fw+vec2(0,e.y),2.5).a);
  vec2 nrm=-gr/(length(gr)+1e-4);
  vec2 L=normalize(mix(sun,moon,NI)-p);
  float face=clamp(dot(nrm,L)*.8+.2,0.,1.);
  float edge=fg.a*(1.-b1)*(1.-b2*.85);
  vec3 fc=fg.rgb;
  fc=mix(fc,fc*vec3(.62,.66,.92),NI);
  vec3 scat=mix(vec3(1.,.66,.5),vec3(.4,.42,.7),NI);
  float near=mix(exp(-ds*1.5),exp(-dm*1.2)*.6,NI);
  fc=mix(fc,scat*.5,near*(1.-b2)*(1.-b1)*.14);
  vec3 rimc=mix(vec3(1.,.82,.56),vec3(.78,.82,1.),NI);
  fc+=rimc*edge*face*(.12+1.9*near*near)*mix(1.,.9,NI);
  c=mix(c,fc,fg.a);
 }
 // a veil of light over everything near the sun, so the edges bleed
 c+=vec3(1.,.82,.55)*exp(-ds*3.4)*.08*(1.-NI)*(1.-fg.a*.85);
 c=mix(vec3(dot(c,vec3(.3,.59,.11))),c,1.08);
 c+=(fract(sin(dot(gl_FragCoord.xy,vec2(12.9898,78.233)))*43758.5453)-.5)*.022;
 c*=1.-.22*smoothstep(.5,1.3,length((uv-.5)*vec2(ar*.6,1.)));
 // earth below the ground when the camera dives: exactly the panel's colour
 vec3 earth=mix(vec3(.957,.937,.906),vec3(.043,.051,.11),NI);
 c=mix(c,earth,smoothstep(-.02,-.34,y));
 o=vec4(c,1.);}`;

// Shaders compile in parallel where the browser can (KHR_parallel_shader_compile), so the page shows at once
// and the world fades in when it is ready instead of blocking the first paint.
const par = gl.getExtension('KHR_parallel_shader_compile');
const sh = (t, s) => { const x = gl.createShader(t); gl.shaderSource(x, s); gl.compileShader(x); return x };
const start = fs => { const p = gl.createProgram(), v = sh(gl.VERTEX_SHADER, VS), f = sh(gl.FRAGMENT_SHADER, fs); gl.attachShader(p, v); gl.attachShader(p, f); gl.bindAttribLocation(p, 0, 'a'); gl.linkProgram(p); return { p, v, f } };
const finish = x => {
  if (!gl.getProgramParameter(x.p, gl.LINK_STATUS)) throw new Error((gl.getShaderInfoLog(x.f) || '') + gl.getProgramInfoLog(x.p));
  const u = {}; return { p: x.p, u: n => u[n] ?? (u[n] = gl.getUniformLocation(x.p, n)) };
};
// Start compiling only after the page has painted once, so text and buttons never wait for the sky.
let t0 = 0, pending = [];
const done = () => !par || pending.every(x => gl.getProgramParameter(x.p, par.COMPLETION_STATUS_KHR));
const wait = () => new Promise(res => { const poll = () => done() ? res() : setTimeout(poll, 16); poll() });
new Promise(r => requestAnimationFrame(() => setTimeout(r, 0))).then(() => {
  t0 = performance.now();
  pending = [start(PAINT), start(KUWA), start(COMP), start(DENS)];
  return wait();
}).then(() => {
let P, K, C, Dn;
try { [P, K, C, Dn] = pending.map(finish) } catch (err) { console.error(err); root.classList.add('nogl'); markReady(null); return }
performance.measure('hk-world-compile', { start: t0, end: performance.now() });
const buf = gl.createBuffer(); gl.bindBuffer(gl.ARRAY_BUFFER, buf); gl.bufferData(gl.ARRAY_BUFFER, new Float32Array([-1, -1, 3, -1, -1, 3]), gl.STATIC_DRAW); gl.enableVertexAttribArray(0); gl.vertexAttribPointer(0, 2, gl.FLOAT, false, 0, 0);
const tex = (mip) => { const t = gl.createTexture(); gl.bindTexture(gl.TEXTURE_2D, t); gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_MIN_FILTER, mip ? gl.LINEAR_MIPMAP_LINEAR : gl.LINEAR); gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_MAG_FILTER, gl.LINEAR); gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_WRAP_S, gl.CLAMP_TO_EDGE); gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_WRAP_T, gl.CLAMP_TO_EDGE); return t };
const A = { t: tex(), f: gl.createFramebuffer() }, B = { t: tex(), f: gl.createFramebuffer() }, F = tex(true), N = { t: tex(), f: gl.createFramebuffer() };
gl.bindTexture(gl.TEXTURE_2D, N.t); gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_MIN_FILTER, gl.NEAREST); gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_MAG_FILTER, gl.NEAREST);
const fgCanvas = document.createElement('canvas');
let frameN = 0, moving = 0;
let W = 1, H = 1, w = 1, hh = 1;
const lights = () => { const portrait = innerWidth / innerHeight < .8; return { sun: portrait ? [.6, .212] : [.665, .215], moon: portrait ? [.42, .86] : [.56, .8] } };
const size = () => {
  const d = level === 2 ? .7 : Math.min(devicePixelRatio || 1, 1.75) * (level === 1 ? .6 : 1);
  W = Math.round(innerWidth * d); H = Math.round(innerHeight * d); cv.width = W; cv.height = H;
  const s = Math.min(1, [1300, 800, 900][level] / Math.max(innerWidth, innerHeight));
  w = Math.max(2, Math.round(innerWidth * s)); hh = Math.max(2, Math.round(innerHeight * s));
  for (const x of [A, B, N]) { gl.bindTexture(gl.TEXTURE_2D, x.t); gl.texImage2D(gl.TEXTURE_2D, 0, gl.RGBA8, w, hh, 0, gl.RGBA, gl.UNSIGNED_BYTE, null); gl.bindFramebuffer(gl.FRAMEBUFFER, x.f); gl.framebufferTexture2D(gl.FRAMEBUFFER, gl.COLOR_ATTACHMENT0, gl.TEXTURE_2D, x.t, 0) }
  const fd = Math.min(devicePixelRatio || 1, 2);
  drawForeground(fgCanvas, Math.round(innerWidth * fd), Math.round(innerHeight * fd));
  gl.bindTexture(gl.TEXTURE_2D, F); gl.pixelStorei(gl.UNPACK_PREMULTIPLY_ALPHA_WEBGL, false);
  gl.texImage2D(gl.TEXTURE_2D, 0, gl.RGBA, gl.RGBA, gl.UNSIGNED_BYTE, fgCanvas); gl.generateMipmap(gl.TEXTURE_2D);
  frameN = 0;
};
let rt; const onResize = () => { clearTimeout(rt); rt = setTimeout(() => { size(); if (RM || level === 2) { draw(); drawFx(performance.now()) } }, 120) };
size(); addEventListener('resize', onResize);
const set = (pr, name, ...v) => gl[`uniform${v.length}f`](pr.u(name), ...v);
const common = pr => { const L = lights(); set(pr, 'T', clock()); set(pr, 'NI', state.night); set(pr, 'CAM', state.cam); set(pr, 'SUN', ...L.sun); set(pr, 'MOON', ...L.moon) };
const draw = (target = null, tw = W, th = H, paint = true) => {
  if (paint) {
  gl.bindFramebuffer(gl.FRAMEBUFFER, N.f); gl.viewport(0, 0, w, hh); gl.useProgram(Dn.p); set(Dn, 'R', w, hh); common(Dn); gl.drawArrays(gl.TRIANGLES, 0, 3);
  gl.bindFramebuffer(gl.FRAMEBUFFER, A.f); gl.useProgram(P.p); gl.activeTexture(gl.TEXTURE0); gl.bindTexture(gl.TEXTURE_2D, N.t); gl.uniform1i(P.u('D'), 0); set(P, 'R', w, hh); common(P); gl.drawArrays(gl.TRIANGLES, 0, 3);
  gl.bindFramebuffer(gl.FRAMEBUFFER, B.f); gl.useProgram(K.p); gl.activeTexture(gl.TEXTURE0); gl.bindTexture(gl.TEXTURE_2D, A.t); gl.uniform1i(K.u('S'), 0); set(K, 'R', w, hh); gl.drawArrays(gl.TRIANGLES, 0, 3);
  }
  gl.bindFramebuffer(gl.FRAMEBUFFER, target); gl.viewport(0, 0, tw, th); gl.useProgram(C.p);
  gl.activeTexture(gl.TEXTURE0); gl.bindTexture(gl.TEXTURE_2D, B.t); gl.uniform1i(C.u('S'), 0);
  gl.activeTexture(gl.TEXTURE1); gl.bindTexture(gl.TEXTURE_2D, F); gl.uniform1i(C.u('FG'), 1);
  set(C, 'R', tw, th); common(C); gl.drawArrays(gl.TRIANGLES, 0, 3); gl.activeTexture(gl.TEXTURE0);
};
// A still of the evening at a fraction of the screen size, for the Panel button's daydream.
const snapshot = (night = 0, scale = .5) => {
  const sw = Math.max(2, Math.round(innerWidth * scale)), shh = Math.max(2, Math.round(innerHeight * scale));
  const t = tex(), f = gl.createFramebuffer();
  gl.bindTexture(gl.TEXTURE_2D, t); gl.texImage2D(gl.TEXTURE_2D, 0, gl.RGBA8, sw, shh, 0, gl.RGBA, gl.UNSIGNED_BYTE, null);
  gl.bindFramebuffer(gl.FRAMEBUFFER, f); gl.framebufferTexture2D(gl.FRAMEBUFFER, gl.COLOR_ATTACHMENT0, gl.TEXTURE_2D, t, 0);
  const keep = { night: state.night, cam: state.cam };
  state.night = night; state.cam = 0;
  draw(f, sw, shh);
  const px = new Uint8Array(sw * shh * 4);
  gl.readPixels(0, 0, sw, shh, gl.RGBA, gl.UNSIGNED_BYTE, px);
  Object.assign(state, keep); frameN = 0;
  gl.bindFramebuffer(gl.FRAMEBUFFER, null); gl.deleteFramebuffer(f); gl.deleteTexture(t);
  const c = document.createElement('canvas'); c.width = sw; c.height = shh;
  const ctx = c.getContext('2d'), img = ctx.createImageData(sw, shh);
  for (let y = 0; y < shh; y++) img.data.set(px.subarray((shh - 1 - y) * sw * 4, (shh - y) * sw * 4), y * sw * 4);
  ctx.putImageData(img, 0, 0);
  return { canvas: c, sun: lights().sun };
};

/* ---------- fireflies and shooting stars ---------- */
const fx = document.getElementById('fx'), cx = fx && fx.getContext('2d');
const fsize = () => { if (!fx) return; const d = Math.min(devicePixelRatio || 1, 2); fx.width = innerWidth * d; fx.height = innerHeight * d; cx.setTransform(d, 0, 0, d, 0, 0) };
fsize(); addEventListener('resize', fsize);
const shots = [], flies = Array.from({ length: 22 }, () => ({ x: Math.random(), y: .55 + Math.random() * .38, p: Math.random() * 6.28, s: .3 + Math.random() * .7, r: 1 + Math.random() * 1.6 }));
const shoot = (x, y) => shots.push({ x: x ?? innerWidth * (.25 + Math.random() * .6), y: y ?? innerHeight * (.05 + Math.random() * .2), vx: -(5 + Math.random() * 4), vy: 2 + Math.random() * 1.6, life: 1 });
let nextShot = performance.now() + 3000;
const drawFx = now => {
  if (!cx) return; cx.clearRect(0, 0, innerWidth, innerHeight);
  const off = state.cam * innerHeight, nightA = .35 + .65 * state.night;
  if (now > nextShot && state.cam < .05) { shoot(); nextShot = now + 4000 + Math.random() * 6000 }
  for (let i = shots.length - 1; i >= 0; i--) { const s = shots[i]; s.x += s.vx; s.y += s.vy; s.life -= .015; if (s.life <= 0) { shots.splice(i, 1); continue }
    const g = cx.createLinearGradient(s.x, s.y - off, s.x - s.vx * 16, s.y - s.vy * 16 - off); g.addColorStop(0, `rgba(255,246,228,${s.life * nightA})`); g.addColorStop(1, 'rgba(255,246,228,0)');
    cx.strokeStyle = g; cx.lineWidth = 1.6; cx.lineCap = 'round'; cx.beginPath(); cx.moveTo(s.x, s.y - off); cx.lineTo(s.x - s.vx * 16, s.y - s.vy * 16 - off); cx.stroke() }
  for (const f of flies) { f.p += .009 * f.s;
    const x = (f.x + Math.sin(f.p * .7) * .025) * innerWidth, y = (f.y + Math.cos(f.p) * .018) * innerHeight - off, a = (.25 + .4 * Math.sin(f.p * 3) ** 2) * (.45 + .55 * state.night);
    const rr = 7 * f.r, g = cx.createRadialGradient(x, y, 0, x, y, rr); g.addColorStop(0, `rgba(255,236,180,${a})`); g.addColorStop(.2, `rgba(255,205,120,${a * .5})`); g.addColorStop(1, 'rgba(255,190,100,0)');
    cx.fillStyle = g; cx.fillRect(x - rr, y - rr, rr * 2, rr * 2) }
};

const tween = (key, to, ms, ease = t => t < .5 ? 4 * t * t * t : 1 - (-2 * t + 2) ** 3 / 2) => new Promise(res => {
  if (RM || ms <= 0 || level === 2) { state[key] = to; draw(); drawFx(performance.now()); return res() }
  const from = state[key], t0 = performance.now();
  moving++;
  const step = now => { const k = Math.min(1, (now - t0) / ms); state[key] = from + (to - from) * ease(k); if (k < 1) requestAnimationFrame(step); else { moving--; res() } };
  requestAnimationFrame(step);
});
world.setTheme = (night, ms = 0) => tween('night', night, ms);
world.dive = (ms = 1300) => tween('cam', 1.4, ms);
world.rise = (ms = 1300) => { state.cam = 1.4; return tween('cam', 0, ms) };
world.draw = () => draw();
world.snapshot = snapshot;
world.ready = true;
markReady(world);
let visible = !document.hidden;
document.addEventListener('visibilitychange', () => { visible = !document.hidden });
// Watchdog: from 2 s after start, every 3 s of visible frames are judged; when more than half are slow,
// one level down. Slow means the painting itself took over 30 ms (software GL blocks right in the call), or
// the frame came 45 to 250 ms after the last one. Longer gaps with a quick paint are the browser throttling
// a hidden or background view, not a slow machine, and are not counted. It never goes back up.
let last = 0, judged = 0, frames = 0, slow = 0;
const still = () => { draw(); drawFx(performance.now()) };
const degrade = () => { level++; root.dataset.world = LEVELS[level]; size(); if (level === 2) still() };
const loop = now => {
  if (level === 2) return;
  if (visible) {
    const b0 = performance.now();
    draw(null, W, H, moving > 0 || frameN++ % (level ? 6 : 3) === 0); drawFx(now);
    const busy = performance.now() - b0, gap = last ? now - last : 0;
    if (gap && now - t0 > 2000 && (busy > 30 || gap < 250)) {
      frames++; if (busy > 30 || gap > 45) slow++;
      if (!judged) judged = now;
      if (now - judged > 3000) { if (slow * 2 > frames) degrade(); judged = now; frames = slow = 0 }
    }
    last = now;
  } else last = 0;
  requestAnimationFrame(loop);
};
if (RM || level === 2) still(); else requestAnimationFrame(loop);
requestAnimationFrame(() => { cv.classList.add('ready'); performance.measure('hk-world-ready', { start: t0, end: performance.now() }) });
});
})();
