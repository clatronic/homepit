// Draws the cockpit around a camera as a panorama for the preview. Needs three and the model as triangles (pa.bin, ca.bin, sa.bin).
// Usage: node view-pano.js <name> <x> <y> <z> with the place from camera.go, then python3 view-pano.py <web folder>
const {chromium}=require('playwright');const fs=require('fs');const http=require('http');
const [name,x,y,z]=process.argv.slice(2);
const srv=http.createServer((q,r)=>{const f='.'+q.url.split('?')[0];if(f==='./'){r.setHeader('content-type','text/html');return r.end('<body style="margin:0"><canvas id=c></canvas>')}r.setHeader('content-type',f.endsWith('.js')?'text/javascript':'application/octet-stream');fs.createReadStream(f).on('error',()=>{r.statusCode=404;r.end()}).pipe(r)}).listen(0);
(async()=>{const b=await chromium.launch({args:['--use-gl=angle','--use-angle=swiftshader','--enable-unsafe-swiftshader']});const p=await b.newPage();p.on('pageerror',e=>console.log(e));
await p.goto(`http://localhost:${srv.address().port}/`);
await p.evaluate(async([x,y,z])=>{const T=await import('/node_modules/three/build/three.module.js');
const g=async(f)=>new Float32Array(await (await fetch(f)).arrayBuffer());const [P,C,D]=await Promise.all(['/pa.bin','/ca.bin','/sa.bin'].map(g));
const geo=new T.BufferGeometry();geo.setAttribute('position',new T.BufferAttribute(P,3));geo.setAttribute('cls',new T.BufferAttribute(C,1));geo.setAttribute('ds',new T.BufferAttribute(D,1));geo.computeVertexNormals();
const m=new T.ShaderMaterial({side:T.DoubleSide,vertexShader:'attribute float cls;attribute float ds;varying float c;varying float d;varying vec3 n;void main(){c=cls;d=ds;n=normal;gl_Position=projectionMatrix*modelViewMatrix*vec4(position,1.);}',
fragmentShader:'varying float c;varying float d;varying vec3 n;void main(){if(c>1.5&&c<3.5)discard;if(gl_FrontFacing&&d<.5)discard;float l=.3+.7*abs(dot(normalize(n),normalize(vec3(.3,.8,-.5))));l*=c<.5?.45:c<1.5?.8:.25;gl_FragColor=vec4(vec3(l),1.);}'});
const s=new T.Scene();s.add(new T.Mesh(geo,m));
const W=2048,H=5216,N=90,V=1;// a quarter of 16384, in strips of one degree
const r=new T.WebGLRenderer({canvas:document.getElementById('c'),preserveDrawingBuffer:true,alpha:true,antialias:false});r.setClearColor(0,0);r.setSize(W,H);r.setScissorTest(true);
const e=[.5252-x,1.3276+ +y,13.3261+ +z];const w=360/8;
window.part=(q)=>{const n=45;for(let i=0;i<n;i++){const a0=Math.round(i*W/n),a1=Math.round((i+1)*W/n);const a=(-180+q*45+(a0+a1)/2/W*45)*Math.PI/180;const h=Math.tan((a1-a0)/W*45*Math.PI/360)*.02;
const c=new T.PerspectiveCamera(70,1,.02,60);c.projectionMatrix.makePerspective(-h,h,V*.02,-V*.02,.02,60);c.projectionMatrixInverse.copy(c.projectionMatrix).invert();
c.position.set(...e);c.lookAt(e[0]-Math.sin(a),e[1],e[2]+Math.cos(a));r.setViewport(a0,0,a1-a0,H);r.setScissor(a0,0,a1-a0,H);r.render(s,c);}
return document.getElementById('c').toDataURL('image/png');};},[x,y,z].map(Number));
for(let q=0;q<8;q++)fs.writeFileSync(`pano-${name}-${q}.png`,Buffer.from((await p.evaluate(q=>window.part(q),q)).split(',')[1],'base64'));
await b.close();srv.close()})();
