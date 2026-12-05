// The globe's two shaders, ported unchanged from docs/design/pages/Main.dc.html.
// aInfo is (kind, route position, seed, speed). Kinds: 0 other land, 1 Latin
// America, 2 route, 3 city dot, 4 city ring. uAsp keeps the globe round on any
// canvas size (the aspect correction).

export const VERTEX_SHADER =
  "attribute vec3 aPos;attribute vec4 aInfo;uniform mat3 uRot;uniform float uTime;uniform float uScale;uniform float uSize;uniform float uFade;uniform float uLift;uniform vec2 uAsp;uniform float uOther;varying float vA;varying float vK;varying float vH;" +
  "void main(){vec3 p=uRot*aPos;float k=aInfo.x;float f=smoothstep(-0.12,0.22,p.z);float s=1.0;float a=1.0;vH=0.0;" +
  "if(k<0.5){s=1.0;a=mix(0.06,0.6,f);}else if(k<1.5){s=1.4;a=mix(0.08,1.0,f);}" +
  "else if(k<2.5){float h=fract(uTime*aInfo.w+aInfo.z);float d=h-aInfo.y;float g=(d>=0.0&&d<0.2)?1.0-d/0.2:0.0;vH=g;s=0.9+1.8*g*g;a=(0.16+0.84*g)*smoothstep(-0.05,0.2,p.z);}" +
  "else if(k<3.5){s=2.6+0.5*sin(uTime*2.2+aInfo.z*6.283);a=f;}" +
  "else{float r=fract(uTime*0.45+aInfo.z);s=3.0+10.0*r;a=(1.0-r)*0.55*f;}" +
  "vA=a*uFade*(k<0.5?uOther:1.0);vK=k;gl_Position=vec4(p.x*uScale*uAsp.x,(p.y*uScale-uLift)*uAsp.y,0.0,1.0);gl_PointSize=s*uSize*(0.8+0.2*p.z);}";

export const FRAGMENT_SHADER =
  "precision mediump float;uniform vec3 uLand;uniform vec3 uAcc;uniform vec3 uHead;varying float vA;varying float vK;varying float vH;" +
  "void main(){vec2 c=gl_PointCoord*2.0-1.0;float r=length(c);if(r>1.0)discard;float edge=1.0-smoothstep(0.75,1.0,r);vec3 col=uLand;float a=vA*edge;" +
  "if(vK>0.5&&vK<1.5)col=uAcc;else if(vK>1.5&&vK<2.5)col=mix(uAcc,uHead,vH);else if(vK>2.5&&vK<3.5)col=uHead;else if(vK>3.5){col=uAcc;a=vA*smoothstep(0.55,0.8,r)*(1.0-smoothstep(0.85,1.0,r));}" +
  "gl_FragColor=vec4(col,a);}";
