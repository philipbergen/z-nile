// E7: WCAG contrast and hue of the mock mark's tokens against the page's gold-e tokens, both themes. Usage: node E7-contrast.js
const lum = h => { const c = [1,3,5].map(i => parseInt(h.slice(i,i+2),16)/255).map(v => v <= 0.03928 ? v/12.92 : Math.pow((v+0.055)/1.055,2.4)); return 0.2126*c[0]+0.7152*c[1]+0.0722*c[2]; };
const cr = (a,b) => { const x=lum(a), y=lum(b); return ((Math.max(x,y)+0.05)/(Math.min(x,y)+0.05)).toFixed(2); };
const hue = h => { const [r,g,b]=[1,3,5].map(i=>parseInt(h.slice(i,i+2),16)/255); const mx=Math.max(r,g,b), mn=Math.min(r,g,b), d=mx-mn; if(!d) return [0,0]; let H = mx===r?((g-b)/d)%6 : mx===g?(b-r)/d+2 : (r-g)/d+4; H*=60; if(H<0)H+=360; const L=(mx+mn)/2, S=d/(1-Math.abs(2*L-1)); return [Math.round(H), Math.round(S*100)]; };
const sets = { light: { mock: "#0f5f7a", "mock-bg": "#e1f3f8", bg: "#f8f7f4", surface: "#ffffff", "surface-2": "#f4f1e8", tint: "#f8efd6", text: "#2c2723", "text-2": "#6e655a" },
               dark:  { mock: "#7fd4ec", "mock-bg": "#123a45", bg: "#241f1b", surface: "#2c2723", "surface-2": "#3a332e", tint: "#3a332e", text: "#fdfcfa", "text-2": "#cfc6ba" } };
for (const [t, v] of Object.entries(sets)) {
  console.log(t, "mock hue/sat", hue(v.mock), "mock-bg hue/sat", hue(v["mock-bg"]));
  for (const bg of ["mock-bg", "bg", "surface", "surface-2", "tint"]) console.log("  mock on", bg, cr(v.mock, v[bg]));
  for (const fg of ["text", "text-2"]) console.log("  ", fg, "on mock-bg", cr(v[fg], v["mock-bg"]));
}
