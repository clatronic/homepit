/* HomePit: draws what the monitors will show, without the simulator. The angles come from monitors.go, the cockpit is a
 * panorama from the camera's place in the A32NX (view-*.webp, tools/view-pano.js). The landscape is made up.
 * SPDX-License-Identifier: GPL-3.0 */
const flypadPreview = (() => {
  'use strict';
  const VIEWS = { free: '', glass: 'glass', cockpit: 'cockpit', freemid: '', glassmid: 'glassmid', cockpitmid: 'cockpitmid' };
  const SHADER = `#version 300 es
precision highp float;
uniform vec4 box; uniform float turn, up, aspect, rain, inside;
uniform sampler2D cabin;
out vec4 color;
float hash(vec2 p) { p = fract(p * vec2(.1031, .1130)); p += dot(p, p.yx + 33.33); return fract((p.x + p.y) * p.x * 7.13); }
float noise(vec2 p) {
  vec2 i = floor(p), f = fract(p); f = f * f * (3. - 2. * f);
  return mix(mix(hash(i), hash(i + vec2(1, 0)), f.x), mix(hash(i + vec2(0, 1)), hash(i + vec2(1, 1)), f.x), f.y);
}
float waves(vec2 p) { float s = 0., a = .5; for (int i = 0; i < 5; i++) { s += a * noise(p); p = p * 2.03 + 17.; a *= .5; } return s; }
// a stripe between two edges, softened by the size of a pixel
float stripe(float x, float a, float b, float w) { return clamp((x - a) / w + .5, 0., 1.) * clamp((b - x) / w + .5, 0., 1.); }
float hills(float a, float seed, float n) { return noise(vec2(a * n, seed)) * .7 + noise(vec2(a * n * 2.7, seed + 5.)) * .3; }
vec3 house(vec3 c, vec3 d, vec2 lo, vec2 hi, float tall, vec3 wall, float rows) {
  vec3 o = vec3(0, 5, 0), a = (vec3(lo.x, 0, lo.y) - o) / d, b = (vec3(hi.x, tall, hi.y) - o) / d, n = min(a, b), f = max(a, b);
  float t = max(max(n.x, n.y), n.z);
  if (t < 0. || t > min(min(f.x, f.y), f.z)) return c;
  vec3 p = o + d * t; float side = n.x > n.z ? p.z : p.x;
  float glass = step(.35, fract(p.y / 4.)) * step(.12, fract(side / 5.)) * step(2., p.y) * rows;
  return mix(mix(wall * (n.x > n.z ? .8 : 1.), vec3(.24, .36, .47), glass), vec3(.66, .77, .88), .15);
}
vec3 land(vec3 d, float px) {
  float az = atan(d.x, d.z), e = d.y / length(d.xz);
  vec3 c = mix(vec3(.72, .84, .94), vec3(.23, .48, .78), pow(clamp(e * 1.6, 0., 1.), .7));
  if (e > .004) {
    vec2 q = d.xz / (e + .06);
    float cloud = smoothstep(.52, .8, waves(q * vec2(.55, .9) + 3.)) * smoothstep(.01, .14, e);
    c = mix(c, vec3(.97), cloud * .85);
  }
  // both ends of the circle meet behind the pilot, out of sight
  float far = .018 + .05 * hills(az + 4., 3., 5.), near = .006 + .018 * hills(az + 4., 9., 14.);
  c = mix(vec3(.47, .59, .72), c, smoothstep(-px, px, e - far));
  c = mix(vec3(.26, .43, .36), c, smoothstep(-px, px, e - near));
  if (e < 0.) {
    float t = -5. / d.y; vec2 p = d.xz * t;
    float w = max(t * px, .02), deep = max(t * px / max(-d.y, .001), .02);
    vec3 grass = mix(vec3(.30, .43, .20), vec3(.43, .53, .27), waves(p * .03)) * mix(.92 + .16 * noise(p * 1.5), 1., smoothstep(.2, 1., deep));
    vec3 tar = vec3(.33, .35, .38) * (.94 + .12 * waves(p * vec2(.5, .06)));
    vec3 g = grass;
    float field = stripe(p.y, -400., 3000., deep);
    g = mix(g, tar * 1.05, stripe(p.x, -193., -170., w) * field);
    g = mix(g, vec3(.85, .7, .2), stripe(p.x, -181.9, -181.1, w) * field);
    g = mix(g, tar * 1.05, stripe(p.y, 220., 243., deep) * stripe(p.x, -182., -20., w));
    g = mix(g, tar, stripe(p.x, -30., 30., w) * field);
    float white = stripe(abs(p.x), 21.6, 22.5, w);
    float dash = mix(stripe(mod(p.y + 6., 50.), 0., 30., deep), .6, smoothstep(10., 40., deep));
    white = max(white, stripe(p.x, -.45, .45, w) * dash);
    white = max(white, stripe(abs(p.x), 6., 12., w) * stripe(p.y, 170., 225., deep));
    g = mix(g, vec3(.93), white * field);
    c = mix(g, vec3(.55, .66, .68), smoothstep(300., 6000., t) * .8);
  }
  c = house(c, d, vec2(-420, 150), vec2(-300, 420), 22., vec3(.78, .80, .82), 1.);
  c = house(c, d, vec2(-330, 470), vec2(-300, 500), 62., vec3(.72, .75, .78), 1.);
  c = house(c, d, vec2(-390, -60), vec2(-280, 90), 26., vec3(.70, .73, .76), 0.);
  c = house(c, d, vec2(260, 160), vec2(330, 330), 18., vec3(.76, .70, .62), 0.);
  c = house(c, d, vec2(240, -40), vec2(300, 60), 14., vec3(.64, .68, .72), 1.);
  return c;
}
void main() {
  vec2 p = (gl_FragCoord.xy - box.xy) / box.zw * 2. - 1.;
  float s = sin(turn), k = cos(turn);
  vec3 r = vec3(p.x * up * aspect, p.y * up, 1.);
  vec3 d = vec3(r.x * k + r.z * s, r.y, r.z * k - r.x * s);
  float az = atan(d.x, d.z), v = d.y / length(d.xz), px = 2. * up / box.w / length(r);
  vec4 frame = inside > .5 ? textureGrad(cabin, vec2(az / 6.2831853 + .5, .5 - v / 2.), vec2(px / 6.28, 0), vec2(0, px / 2.)) : vec4(0);
  vec3 look = normalize(d); float shine = 0.;
  if (rain > .5) {
    for (int i = 0; i < 2; i++) {
      float size = i == 0 ? .04 : .017;
      vec2 g = vec2(az, v) / size + float(i) * 31., cell = floor(g);
      float h = hash(cell + 7.), radius = (.12 + .2 * hash(cell + 3.)) * step(.62, h);
      vec2 at = fract(g) - .5 - (vec2(hash(cell + 11.), hash(cell + 19.)) - .5) * .4;
      at.y *= .85;
      float l = length(at) / max(radius, .001);
      if (l < 1.) { // a drop turns the picture upside down
        float a = -at.x / radius * .5 + az; look = normalize(vec3(sin(a), .06 - at.y / radius * .4, cos(a)));
        shine = .32 * smoothstep(.55, 1., l) * (at.y < 0. ? 1. : -.7) + .5 * smoothstep(.28, .1, length(at / radius - vec2(-.35, .45)));
      }
    }
  }
  vec3 c = land(look, px) + shine;
  color = vec4(mix(c, frame.rgb / max(frame.a, .01) * vec3(.62, .70, .80), frame.a), 1.);
}`;

  // of returns a function that draws a list of pictures: { x, y, w, h } in pixels of the canvas, turn and height in degrees.
  return function of(canvas) {
    const gl = canvas.getContext('webgl2', { antialias: false, preserveDrawingBuffer: true });
    if (!gl) return null;
    let at, program, textures, last;
    function start() {
      program = gl.createProgram();
      for (const [type, text] of [[gl.VERTEX_SHADER, '#version 300 es\nvoid main() { gl_Position = vec4(gl_VertexID == 1 ? 3 : -1, gl_VertexID == 2 ? 3 : -1, 0, 1); }'], [gl.FRAGMENT_SHADER, SHADER]]) {
        const s = gl.createShader(type);
        gl.shaderSource(s, text);
        gl.compileShader(s);
        gl.attachShader(program, s);
      }
      gl.linkProgram(program);
      if (!gl.getProgramParameter(program, gl.LINK_STATUS) && !gl.isContextLost()) throw new Error(gl.getProgramInfoLog(program) || 'shader');
      gl.useProgram(program);
      at = (name) => gl.getUniformLocation(program, name);
      textures = {};
      gl.enable(gl.SCISSOR_TEST);
    }
    start();
    canvas.addEventListener('webglcontextlost', (e) => e.preventDefault());
    canvas.addEventListener('webglcontextrestored', () => { start(); if (last) draw(...last); });

    async function load(name, wide) {
      const img = new Image();
      img.src = `/_app/view-${name}.webp`;
      await img.decode();
      // A small preview needs no large picture. The memory of a phone is short.
      const w = Math.min(wide > 1600 ? 8192 : 2048, gl.getParameter(gl.MAX_TEXTURE_SIZE), img.width);
      const c = document.createElement('canvas');
      c.width = w;
      c.height = Math.round(img.height * w / img.width);
      c.getContext('2d').drawImage(img, 0, 0, c.width, c.height);
      const t = gl.createTexture();
      gl.bindTexture(gl.TEXTURE_2D, t);
      gl.pixelStorei(gl.UNPACK_PREMULTIPLY_ALPHA_WEBGL, true);
      gl.texImage2D(gl.TEXTURE_2D, 0, gl.RGBA, gl.RGBA, gl.UNSIGNED_BYTE, c);
      gl.generateMipmap(gl.TEXTURE_2D);
      gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_MIN_FILTER, gl.LINEAR_MIPMAP_LINEAR);
      gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_WRAP_S, gl.REPEAT);
      gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_WRAP_T, gl.CLAMP_TO_EDGE);
      return t;
    }

    async function draw(view, list) {
      const mine = last = [view, list];
      const name = VIEWS[view];
      if (name) {
        textures[name] ||= load(name, canvas.width);
        const t = await textures[name];
        if (last !== mine) return; // something newer is on its way
        gl.bindTexture(gl.TEXTURE_2D, t);
      }
      gl.uniform1f(at('inside'), name ? 1 : 0);
      gl.uniform1f(at('rain'), view.startsWith('glass') ? 1 : 0);
      gl.scissor(0, 0, canvas.width, canvas.height);
      gl.clearColor(0, 0, 0, 0);
      gl.clear(gl.COLOR_BUFFER_BIT);
      for (const p of list) {
        const y = canvas.height - p.y - p.h;
        gl.viewport(p.x, y, p.w, p.h);
        gl.scissor(p.x, y, p.w, p.h);
        gl.uniform4f(at('box'), p.x, y, p.w, p.h);
        gl.uniform1f(at('turn'), p.turn * Math.PI / 180);
        gl.uniform1f(at('up'), Math.tan(p.height * Math.PI / 360));
        gl.uniform1f(at('aspect'), p.w / p.h);
        gl.drawArrays(gl.TRIANGLES, 0, 3);
      }
      canvas.dataset.view = view; // for the tests
    }
    return draw;
  };
})();
